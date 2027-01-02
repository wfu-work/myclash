package client

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"myclash/internal/insight"
)

func TestMain(m *testing.M) {
	if WorkerMode() {
		os.Exit(RunWorker())
	}
	os.Exit(m.Run())
}
func TestSanitize(t *testing.T) {
	a := account{Data: []byte(`mixed-port: 80
external-controller: 0.0.0.0:80
allow-lan: true
unified-delay: false
secret: bad
dns: {enable: true, listen: "0.0.0.0:53"}
tun: {enable: true}
listeners: [malicious]
post-up: malicious
proxies: [{name: a, type: socks5, server: 127.0.0.1, port: 3333}]
`)}
	b, n, e := config(a, "global", 8888, "127.0.0.1:9000", "good", "", false)
	if e != nil || n != 1 {
		t.Fatal(n, e)
	}
	var m object
	yaml.Unmarshal(b, &m)
	if strings.Contains(string(b), "0.0.0.0") || strings.Contains(string(b), "malicious") || m["secret"] != "good" || m["allow-lan"] != false || m["tun"] != nil || m["mixed-port"] != 8888 {
		t.Fatal(string(b))
	}
	if m["unified-delay"] != true {
		t.Error("subscription disabled unified delay")
	}
	for _, bad := range []string{"plain text", "proxies: []", "proxy-providers: {p: {type: file, path: /etc/hosts}}"} {
		if _, _, err := config(account{Data: []byte(bad)}, "rule", 1, "", "", "", false); err == nil {
			t.Fatal("accepted invalid profile")
		}
	}
}

func TestDownload(t *testing.T) {
	h := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=20; download=80; total=1000; expire=100")
		io.WriteString(w, "proxies: []")
	}))
	defer h.Close()
	a, e := readProfile(t.Context(), h.URL+"/?token=private", false, h.Client().Transport)
	if e != nil || a.Used != 100 || a.Total != 1000 || a.Expire != 100 || strings.Contains(a.Name, "private") {
		t.Fatal(e)
	}
	if _, e = readProfile(t.Context(), "http://example.com/token", false, nil); e == nil {
		t.Fatal("insecure subscription")
	}
}

func testKey(bool) ([]byte, error) { return bytes.Repeat([]byte{31}, 32), nil }

func TestLayoutDefaults(t *testing.T) {
	s := store{dir: t.TempDir(), key: testKey}
	if d, err := s.load(); err != nil || !d.FloatingCanvas || d.CompactDensity || d.FontSize != 14 || d.UIFont != "" {
		t.Fatalf("expected floating layout with comfortable density and system font at 14 px: %v", err)
	}
	// Older configurations omit both layout preferences.
	if err := s.unlock(true); err != nil {
		t.Fatal(err)
	}
	old := []byte(`{"Theme":"dark","Port":8899,"LongChart":true}`)
	if err := os.WriteFile(filepath.Join(s.dir, "profiles.bin"), s.aead.Seal(nil, nil, old, nil), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := s.load()
	if err != nil || !d.FloatingCanvas || d.CompactDensity || d.FontSize != 14 || d.UIFont != "" || d.Port != 8899 || d.Theme != "dark" || !d.LongChart {
		t.Fatal("legacy preferences were not preserved", err)
	}
}

func TestFontSizeBounds(t *testing.T) {
	for input, expected := range map[int]int{-1: 14, 0: 14, 7: 11, 11: 11, 15: 15, 18: 18, 30: 18} {
		if got := ClampFontSize(input); got != expected {
			t.Errorf("font size %d became %d, want %d", input, got, expected)
		}
	}
}

func TestStorage(t *testing.T) {
	dir := t.TempDir()
	s := store{dir: dir, key: testKey}
	d, _ := s.load()
	d.Accounts = []account{{Source: "https://example.com/password", Data: []byte("secret")}}
	if e := s.save(d); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(dir, "profiles.bin")
	b, _ := os.ReadFile(p)
	if bytes.Contains(b, []byte("password")) {
		t.Fatal("plaintext URL")
	}
	if v, e := s.load(); e != nil || v.Accounts[0].Source != d.Accounts[0].Source {
		t.Fatal(e)
	}
	b[4] ^= 1
	os.WriteFile(p, b, 0600)
	if _, e := s.load(); e == nil {
		t.Fatal("tampering went undetected")
	}
}

func TestCoreIntegration(t *testing.T) {
	path := os.Getenv("MYCLASH_TEST_CORE")
	if path == "" {
		t.Skip("set MYCLASH_TEST_CORE to the local Mihomo binary")
	}
	path, _ = filepath.Abs(path)
	// Real Mihomo, distinct loopback HTTP proxies. No external hosts or OS proxy writes.
	upstream := func(label string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "CONNECT" {
				io.WriteString(w, label)
				return
			}
			conn, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
			if _, err := http.ReadRequest(rw.Reader); err != nil {
				return
			}
			io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 3\r\nConnection: close\r\n\r\n"+label)
		}))
	}
	one, two := upstream("one"), upstream("two")
	defer one.Close()
	defer two.Close()
	port := func(h *httptest.Server) string { return strconv.Itoa(h.Listener.Addr().(*net.TCPAddr).Port) }
	src := `proxies:
  - {name: "第一站", type: http, server: 127.0.0.1, port: ` + port(one) + `}
  - {name: "第二站", type: http, server: 127.0.0.1, port: ` + port(two) + `}
proxy-groups:
  - {name: "线路", type: select, proxies: ["第一站", "第二站"]}
  - {name: "备用", type: select, proxies: ["第二站"]}
rules: ["MATCH,线路"]
`
	dir := t.TempDir()
	f := filepath.Join(dir, "test.yaml")
	os.WriteFile(f, []byte(src), 0600)
	s := New(dir, path, testKey, nil)
	defer s.Close()
	wait := func(check func(Snapshot) bool) Snapshot {
		until := time.Now().Add(12 * time.Second)
		for time.Now().Before(until) {
			v := s.View()
			if v.Busy == "" && check(v) {
				return v
			}
			if v.Problem != "" {
				t.Fatal(v.Problem)
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("timeout %#v", s.View())
		return Snapshot{}
	}
	wait(func(v Snapshot) bool { return v.Port > 0 })
	s.Dispatch(Action{Op: "scope", Value: "local"})
	wait(func(v Snapshot) bool { return v.Scope == "local" })
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	mixed := l.Addr().(*net.TCPAddr).Port
	l.Close()
	s.Dispatch(Action{Op: "port", Num: mixed})
	wait(func(v Snapshot) bool { return v.Port == mixed })
	s.Dispatch(Action{Op: "file", Value: f})
	wait(func(v Snapshot) bool { return v.Active != "" })
	s.Dispatch(Action{Op: "connect"})
	v := wait(func(v Snapshot) bool { return v.Online() })
	t.Log("Mihomo", v.Version, v.Groups)
	checkRoute := func(host, want string) {
		u, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(mixed))
		h := http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}, Timeout: 3 * time.Second}
		r, e := h.Get("http://" + host + "/")
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if string(b) != want {
			t.Fatalf("wrong route %d %s", r.StatusCode, b)
		}
	}
	probe := func(want string) { checkRoute("192.0.2.1", want) }
	probe("one")
	// Changing a local override revalidates the sanitized subscription and
	// restarts this local-only session. Test matching and nonmatching hosts.
	pinned := insight.Overrides{Rules: []insight.Rule{{Domain: "route.invalid", Target: "备用", Suffix: true}}}
	s.Dispatch(Action{Op: "overrides", Value: v.Active, Overrides: &pinned})
	wait(func(v Snapshot) bool { return v.Online() && v.CanUndo })
	checkRoute("a.route.invalid", "two")
	probe("one")
	s.Dispatch(Action{Op: "undoOverrides", Value: v.Active})
	wait(func(v Snapshot) bool { return v.Online() && !v.CanUndo })
	checkRoute("a.route.invalid", "one")
	s.Dispatch(Action{Op: "choose", Value: "线路", Text: "第二站"})
	wait(func(v Snapshot) bool { return len(v.Groups) > 0 && v.Groups[0].Now == "第二站" })
	probe("two")
	wait(func(v Snapshot) bool { return v.Download > 0 })
	s.Dispatch(Action{Op: "mode", Value: "global"})
	wait(func(v Snapshot) bool { return v.Mode == "global" })
	s.Dispatch(Action{Op: "choose", Value: "GLOBAL", Text: "线路"})
	wait(func(v Snapshot) bool { return v.Groups[0].Now == "线路" })
	probe("two")
	s.Dispatch(Action{Op: "stop"})
	v = wait(func(v Snapshot) bool { return !v.Online() })
	if v.Groups[0].Name != "GLOBAL" || v.Groups[0].Now != "线路" {
		t.Errorf("offline preview lost chosen group: %+v", v.Groups[0])
	}
	s.Dispatch(Action{Op: "mode", Value: "rule"})
	wait(func(v Snapshot) bool { return v.Mode == "rule" })
	s.Dispatch(Action{Op: "connect"})
	wait(func(v Snapshot) bool { return v.Online() })
	probe("two")
	s.Dispatch(Action{Op: "stop"})
	wait(func(v Snapshot) bool { return !v.Online() })
	old := s.View().Active
	os.WriteFile(f, []byte("not a profile"), 0600)
	s.Dispatch(Action{Op: "refresh", Value: old})
	v = wait(func(v Snapshot) bool { return v.Problem != "" })
	if v.Active != old {
		t.Fatal("failed refresh replaced active profile")
	}
}

func TestOfflineSpeedTestUsesSavedSelection(t *testing.T) {
	path := os.Getenv("MYCLASH_TEST_CORE")
	if path == "" {
		t.Skip("set MYCLASH_TEST_CORE")
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(15 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	a := account{
		Profile: Profile{ID: "saved"},
		Choices: map[string]string{"线路": "REJECT"},
		Data: []byte(`proxies:
  - {name: loop, type: http, server: 127.0.0.1, port: 8081}
proxy-groups:
  - {name: 线路, type: select, proxies: [DIRECT, REJECT]}
`),
	}
	s := Service{
		path: path, disk: store{dir: t.TempDir()},
		db: database{Settings: Settings{Active: a.ID, Mode: "rule"}, Accounts: []account{a}},
	}
	_, err := s.withTestCore(t.Context(), func(c *core, groups []Group) (string, error) {
		if groups[0].Name != "线路" || groups[0].Now != "REJECT" {
			t.Errorf("temporary core has wrong selection: %+v", groups)
		}
		if d, err := c.testGroupAt(t.Context(), "线路", target.URL); d >= 0 || err == nil {
			t.Errorf("REJECT masked by healthy DIRECT: %d, %v", d, err)
		}
		if err := c.choose(t.Context(), "线路", "DIRECT"); err != nil {
			t.Fatal(err)
		}
		if d, err := c.testGroupAt(t.Context(), "线路", target.URL); d <= 0 || err != nil {
			t.Errorf("DIRECT probe failed: %d, %v", d, err)
		} else {
			t.Logf("selected DIRECT probe: %d ms", d)
		}
		return "", nil
	})
	if err != nil || s.core != nil || s.state.Online() {
		t.Fatal("temporary test session", err)
	}
}

func TestWorkerDisconnectAndBusyPort(t *testing.T) {
	path := os.Getenv("MYCLASH_TEST_CORE")
	if path == "" {
		t.Skip("set MYCLASH_TEST_CORE")
	}
	path, _ = filepath.Abs(path)
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	a := account{Data: []byte("proxies: [{name: loop, type: socks5, server: 127.0.0.1, port: 2001}]\n")}
	dir := filepath.Join(t.TempDir(), "core", "sample")
	cfg := Settings{Scope: "local", Mode: "rule", Port: l.Addr().(*net.TCPAddr).Port}
	if _, e = startCore(t.Context(), path, dir, a, cfg, "", false); e == nil {
		t.Fatal("missed occupied port")
	}
	l.Close()
	// A TCP-only handshake cannot prove that the mixed listener can relay UDP.
	udp, err := net.ListenPacket("udp4", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	got, err := startCore(ctx, path, dir, a, cfg, "", false)
	cancel()
	udp.Close()
	if got != nil {
		got.stop()
	}
	if err == nil || !strings.Contains(err.Error(), "UDP") {
		t.Errorf("occupied UDP port was not diagnosed: %v", err)
	}
	c, e := startCore(t.Context(), path, dir, a, cfg, "", false)
	if e != nil {
		t.Fatal(e)
	}
	defer c.stop()
	groups, e := c.groups(t.Context(), "rule")
	if e != nil || len(groups) == 0 || groups[0].Name != "myclash" || groups[0].Now != "loop" {
		t.Fatal(groups, e)
	}
	// A slow first response must not count toward the second request's delay.
	const warmup = 150 * time.Millisecond
	var probes atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if probes.Add(1) == 1 {
			time.Sleep(warmup)
		}
		time.Sleep(15 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	start := time.Now()
	delay, err := c.testAt(t.Context(), "DIRECT", target.URL+"/generate_204")
	elapsed := time.Since(start)
	if err != nil || delay <= 0 {
		t.Fatal("local core delay probe", delay, err)
	}
	if probes.Load() != 2 || elapsed-time.Duration(delay)*time.Millisecond < warmup {
		t.Fatalf("expected unified delay, got %d requests, %d ms reported in %v", probes.Load(), delay, elapsed)
	}
	t.Logf("Mihomo local HTTP 204 probe: %d ms reported in %v", delay, elapsed)
	// EOF with no Q is exactly what the worker observes when the UI dies.
	c.pipe.Close()
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
		t.Fatal("orphan worker")
	}
	probe, e := net.Listen("tcp4", l.Addr().String())
	if e != nil {
		t.Fatal("orphan proxy", e)
	}
	probe.Close()
}

func TestDailyUpdate(t *testing.T) {
	now := time.Now()
	s := Service{db: database{Settings: Settings{Daily: true, Active: "active"}, Accounts: []account{{Profile: Profile{ID: "active", Remote: true, Updated: now.Add(-25 * time.Hour)}}}}}
	if s.due(now) != "active" {
		t.Fatal("skipped due refresh")
	}
	s.retryAt = now.Add(time.Hour)
	if s.due(now) != "" {
		t.Fatal("ignored backoff")
	}
	s.core = &core{}
	if s.due(now.Add(2*time.Hour)) != "" {
		t.Fatal("interrupted live connection")
	}
	s.core = nil
	s.db.Accounts[0].Remote = false
	if s.due(now.Add(2*time.Hour)) != "" {
		t.Fatal("read local file in background")
	}
}

func TestOfflineGeoProfileValidation(t *testing.T) {
	path := os.Getenv("MYCLASH_TEST_CORE")
	if path == "" {
		t.Skip("set MYCLASH_TEST_CORE")
	}
	path, _ = filepath.Abs(path)

	// Block any external Geo database download so validation and startup must
	// succeed purely from local/bundled Geo data.
	dead, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadProxy := "http://" + dead.Addr().String()
	dead.Close()
	t.Setenv("HTTP_PROXY", deadProxy)
	t.Setenv("HTTPS_PROXY", deadProxy)
	t.Setenv("ALL_PROXY", deadProxy)

	profileYAML := `dns:
  enable: true
  enhanced-mode: fake-ip
  fake-ip-filter:
    - geosite:private
    - geosite:cn
  nameserver:
    - 223.5.5.5
  fallback:
    - 1.1.1.1
  fallback-filter:
    geoip: true
    geoip-code: CN
    geosite:
      - gfw
  nameserver-policy:
    geosite:cn,private:
      - 223.5.5.5
    geosite:geolocation-!cn:
      - 1.1.1.1
proxies:
  - {name: "测试节点", type: socks5, server: 127.0.0.1, port: 2080}
proxy-groups:
  - {name: "主力线路", type: select, proxies: ["测试节点", "DIRECT"]}
rules:
  - GEOIP,private,DIRECT,no-resolve
  - GEOSITE,cn,DIRECT
  - GEOSITE,geolocation-!cn,主力线路
  - GEOIP,CN,DIRECT
  - IP-ASN,13335,DIRECT,no-resolve
  - MATCH,主力线路
`
	sub := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, profileYAML)
	}))
	defer sub.Close()
	prevTransport := http.DefaultTransport
	http.DefaultTransport = sub.Client().Transport
	defer func() { http.DefaultTransport = prevTransport }()

	dir := t.TempDir()
	s := New(dir, path, testKey, nil)
	defer s.Close()

	wait := func(check func(Snapshot) bool) Snapshot {
		t.Helper()
		until := time.Now().Add(15 * time.Second)
		for time.Now().Before(until) {
			v := s.View()
			if v.Problem != "" {
				t.Fatalf("unexpected problem: %s", v.Problem)
			}
			if v.Busy == "" && check(v) {
				return v
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("timeout waiting for state: %#v", s.View())
		return Snapshot{}
	}

	wait(func(v Snapshot) bool { return v.Port > 0 })
	s.Dispatch(Action{Op: "scope", Value: "local"})
	wait(func(v Snapshot) bool { return v.Scope == "local" })
	portListener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mixed := portListener.Addr().(*net.TCPAddr).Port
	portListener.Close()
	s.Dispatch(Action{Op: "port", Num: mixed})
	wait(func(v Snapshot) bool { return v.Port == mixed })

	// 1. First remote import with GEOIP / GEOSITE / IP-ASN rules must pass offline.
	startImport := time.Now()
	prevRev := s.View().Revision
	s.Dispatch(Action{Op: "import", Value: sub.URL + "/sub/test"})
	v := wait(func(v Snapshot) bool { return v.Revision > prevRev && v.Active != "" })
	if elapsed := time.Since(startImport); elapsed > 8*time.Second {
		t.Fatalf("geo import unexpectedly slow (%v); expected local geo seed", elapsed)
	}
	for _, name := range []string{"geoip.metadb", "GeoSite.dat", "ASN.mmdb"} {
		if st, err := os.Stat(filepath.Join(dir, "geo", name)); err != nil || st.Size() == 0 {
			t.Fatalf("missing shared geo cache %s: %v", name, err)
		}
	}
	firstID := v.Active

	// 2. Refresh allocates a new core/<id> directory and removes the old one;
	// Geo data must still be available offline across revisions.
	prevRev = v.Revision
	s.Dispatch(Action{Op: "refresh", Value: firstID})
	v = wait(func(v Snapshot) bool { return v.Revision > prevRev && v.Active != firstID })

	// 3. Starting the core with Geo rules must also succeed offline.
	s.Dispatch(Action{Op: "connect"})
	wait(func(v Snapshot) bool { return v.Online() })
	s.Dispatch(Action{Op: "stop"})
	wait(func(v Snapshot) bool { return !v.Online() })
}

func TestForeignTunBypassPreservesDNSAndLoopback(t *testing.T) {
	a := account{Data: []byte(`dns:
  enable: true
  nameserver: [223.5.5.5]
proxies:
  - {name: local1, type: http, server: 127.0.0.1, port: 8080}
  - {name: local2, type: socks5, server: localhost, port: 1080}
  - {name: remote1, type: vless, server: hk.example.com, port: 443, interface-name: bad0}
`)}
	b, _, err := config(a, "rule", 7890, "127.0.0.1:9090", "sec", "en0", false)
	if err != nil {
		t.Fatal(err)
	}
	var m object
	if err := yaml.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["interface-name"] != "en0" {
		t.Fatalf("expected top-level en0, got %v", m["interface-name"])
	}
	dns, _ := m["dns"].(object)
	ns, _ := dns["nameserver"].([]any)
	if len(ns) != 1 || ns[0] != "223.5.5.5" {
		t.Fatalf("foreign tun bypass overwrote subscription DNS: %#v", dns)
	}
	list, _ := m["proxies"].([]any)
	p0, p1, p2 := list[0].(object), list[1].(object), list[2].(object)
	if p0["interface-name"] != "lo0" || p1["interface-name"] != "lo0" || p2["interface-name"] != nil {
		t.Fatalf("unexpected proxy interface bindings: %#v", list)
	}
}

func TestOfflineEphemeralSpeedTest(t *testing.T) {
	path := os.Getenv("MYCLASH_TEST_CORE")
	if path == "" {
		t.Skip("set MYCLASH_TEST_CORE")
	}
	path, _ = filepath.Abs(path)
	dir := t.TempDir()
	f1 := filepath.Join(dir, "p1.yaml")
	f2 := filepath.Join(dir, "p2.yaml")
	dead, _ := net.Listen("tcp4", "127.0.0.1:0")
	deadPort := strconv.Itoa(dead.Addr().(*net.TCPAddr).Port)
	dead.Close()
	yamlBody := "proxies:\n  - {name: n1, type: socks5, server: 127.0.0.1, port: " + deadPort + "}\n  - {name: n2, type: socks5, server: 127.0.0.1, port: " + deadPort + "}\nproxy-groups:\n  - {name: g1, type: select, proxies: [n1, n2, DIRECT]}\nrules: [\"MATCH,g1\"]\n"
	os.WriteFile(f1, []byte(yamlBody), 0600)
	os.WriteFile(f2, []byte(yamlBody), 0600)

	s := New(dir, path, testKey, nil)
	defer s.Close()
	wait := func(fn func(Snapshot) bool) Snapshot {
		t.Helper()
		end := time.Now().Add(15 * time.Second)
		for time.Now().Before(end) {
			v := s.View()
			if v.Busy == "" && fn(v) {
				return v
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timeout: %#v", s.View())
		return Snapshot{}
	}
	wait(func(v Snapshot) bool { return v.Port > 0 })
	prev := s.View().Revision
	s.Dispatch(Action{Op: "file", Value: f1})
	v := wait(func(v Snapshot) bool { return v.Revision > prev && v.Active != "" })
	if v.Online() || v.Groups[0].Nodes[0].Delay != 0 || v.Groups[0].Nodes[1].Delay != 0 {
		t.Fatalf("expected offline unmeasured state: %#v", v)
	}

	// Single-node test while offline: tests only n1, keeps n2 unmeasured, stays offline.
	prev = v.Revision
	s.Dispatch(Action{Op: "test", Value: "n1"})
	v = wait(func(v Snapshot) bool { return v.Revision > prev })
	if v.Online() || len(v.Testing) != 0 || v.Groups[0].Nodes[0].Delay == 0 || v.Groups[0].Nodes[1].Delay != 0 {
		t.Fatalf("expected only n1 measured while offline: %#v", v.Groups)
	}

	// Batch test while offline: measures both n1 and n2, stays offline.
	prev = v.Revision
	s.Dispatch(Action{Op: "batch", Value: "g1"})
	v = wait(func(v Snapshot) bool { return v.Revision > prev })
	if v.Online() || len(v.Testing) != 0 || v.Groups[0].Nodes[0].Delay == 0 || v.Groups[0].Nodes[1].Delay == 0 {
		t.Fatalf("expected offline measured delays after batch without going online: %#v", v.Groups)
	}

	// Importing/switching to another profile must clear previous profile's in-memory delays.
	prev = v.Revision
	s.Dispatch(Action{Op: "file", Value: f2})
	v = wait(func(v Snapshot) bool { return v.Revision > prev })
	if v.Groups[0].Nodes[0].Delay != 0 {
		t.Fatalf("leaked delay across active profile change: %#v", v.Groups)
	}
}
