package desktop

import (
	"bufio"
	"bytes"
	"fmt"
	"image/png"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"myclash/internal/client"
)

func TestMain(m *testing.M) {
	if client.WorkerMode() {
		os.Exit(client.RunWorker())
	}
	os.Exit(m.Run())
}

// Drive real MyGo controls against a private service, two local CONNECT
// endpoints and a real Mihomo. No OS proxy writes or remote traffic.
func TestNativeLoopback(t *testing.T) {
	path := os.Getenv("MYCLASH_TEST_CORE")
	if path == "" {
		t.Skip("set MYCLASH_TEST_CORE")
	}
	upstream := func(label string) int {
		h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "CONNECT" {
				http.Error(w, "CONNECT expected", 405)
				return
			}
			conn, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(100 * time.Second))
			fmt.Fprintf(conn, "HTTP/1.1 200 Connection Established\r\n\r\n%s\n", label)
			// Reply with two bytes for each input byte, just like an expanding download.
			var buf [16384]byte
			for {
				n, err := rw.Reader.Read(buf[:])
				if n > 0 {
					if _, e := conn.Write(buf[:n]); e != nil {
						return
					}
					if _, e := conn.Write(buf[:n]); e != nil {
						return
					}
				}
				if err != nil {
					return
				}
			}
		}))
		t.Cleanup(h.Close)
		return h.Listener.Addr().(*net.TCPAddr).Port
	}
	root := t.TempDir()
	file := filepath.Join(root, "本机回环验证.yaml")
	src := fmt.Sprintf(`proxies:
  - {name: "回环一号", type: http, server: 127.0.0.1, port: %d}
  - {name: "回环二号", type: http, server: 127.0.0.1, port: %d}
proxy-groups:
  - {name: "测试线路", type: select, proxies: ["回环一号", "回环二号"]}
rules: ["MATCH,测试线路"]
`, upstream("one"), upstream("two"))
	if err := os.WriteFile(file, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	// Only this test process trusts the local TLS test server.
	source := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=1048576; download=2097152; total=536870912; expire=1956528000")
		io.WriteString(w, src)
	}))
	defer source.Close()
	previous := http.DefaultTransport
	http.DefaultTransport = source.Client().Transport
	defer func() { http.DefaultTransport = previous }()
	port, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := port.Addr().String()
	mixed := port.Addr().(*net.TCPAddr).Port
	port.Close()
	key := func(bool) ([]byte, error) { return bytes.Repeat([]byte{76}, 32), nil }
	svc := client.New(root, path, key, nil)
	defer func() { svc.Close() }()
	a := &App{Backend: svc}
	view := ui.NewTester(a.View, 1192, 778)
	wait := func(test func(client.Snapshot) bool) {
		t.Helper()
		end := time.Now().Add(12 * time.Second)
		for time.Now().Before(end) {
			v := svc.View()
			if v.Problem != "" {
				t.Fatal(v.Problem)
			}
			if v.Busy == "" && test(v) {
				view.Frame()
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("unexpected state %v %v", svc.View().Notice, view.Texts())
	}
	ready := func(v client.Snapshot) bool { return v.Port > 0 }
	wait(ready)
	run := func(fn func()) {
		t.Helper()
		prev := svc.View().Revision
		fn()
		wait(func(v client.Snapshot) bool { return v.Revision > prev })
	}
	click := func(label string) {
		t.Helper()
		if e := view.Click(label); e != nil {
			t.Fatal(e, view.Texts())
		}
	}
	snap := func(name string) {
		if folder := os.Getenv("MYCLASH_SHOTS"); folder != "" {
			if err := os.MkdirAll(folder, 0755); err != nil {
				t.Fatal(err)
			}
			out, err := os.Create(filepath.Join(folder, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer out.Close()
			if err = png.Encode(out, view.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	run(func() { svc.Dispatch(client.Action{Op: "scope", Value: "local"}) })
	if svc.View().Scope != "local" {
		t.Fatal("test requires local mode")
	}
	run(func() { svc.Dispatch(client.Action{Op: "port", Num: mixed}) })
	run(func() { a.dispatch(client.Action{Op: "file", Value: file}) })
	fileID := svc.View().Active
	click("订阅管理")
	click("导入订阅")
	view.Key(ui.Shift, ui.KeyTab)
	view.Type("本机 HTTPS 测试")
	view.Key(0, ui.KeyTab)
	view.Type(source.URL)
	if a.url != source.URL || a.name != "本机 HTTPS 测试" {
		t.Fatal("input focus", a.name, view.Texts())
	}
	run(func() { view.Key(0, ui.KeyEnter) })
	remote := svc.View().ActiveProfile()
	if !remote.Remote || remote.Used != 3<<20 || remote.Total != 512<<20 || a.opened {
		t.Fatal("TLS form or quota", view.Texts())
	}
	if len(svc.View().Groups) == 0 {
		t.Fatal("offline catalog missing")
	}
	click("代理节点")
	run(func() { click("添加到常用 回环二号") })
	run(func() { click("添加到常用 回环一号") })
	run(func() { click("回环二号") })
	if svc.View().Online() || svc.View().Groups[0].Now != "回环二号" {
		t.Fatal("offline choice failed")
	}
	click("连接概览")
	run(func() { click("立即连接") })
	dial := func(want string) net.Conn {
		t.Helper()
		conn, e := net.DialTimeout("tcp", addr, 2*time.Second)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { conn.Close() })
		conn.SetDeadline(time.Now().Add(95 * time.Second))
		io.WriteString(conn, "CONNECT 192.0.2.1:443 HTTP/1.1\r\nHost: 192.0.2.1:443\r\n\r\n")
		br := bufio.NewReader(conn)
		resp, e := http.ReadResponse(br, &http.Request{Method: "CONNECT"})
		if e != nil || resp.StatusCode != 200 {
			t.Fatal("proxy response", e)
		}
		got, e := br.ReadString('\n')
		if e != nil || got != want+"\n" {
			t.Fatalf("route %q != %s (%v)", got, want, e)
		}
		return conn
	}
	dial("two")
	run(func() { click("回环一号") })
	conn := dial("one")
	long := os.Getenv("MYCLASH_LONG_TEST") == "1"
	rounds := 3
	if long {
		rounds = 61
	}
	for i := range rounds {
		size := (i + 1) * 128 * 1024
		if long {
			size = (rand.IntN(30) + 1) * 16384
		}
		payload := bytes.Repeat([]byte("x"), size)
		if _, e := conn.Write(payload); e != nil {
			t.Fatal(e)
		}
		if _, e := io.CopyN(io.Discard, conn, int64(2*size)); e != nil {
			t.Fatal(e)
		}
		wait(func(v client.Snapshot) bool { return len(v.History) > i && len(v.Connections) > 0 })
	}
	if svc.View().Upload == 0 || svc.View().Download == 0 {
		t.Fatal("no actual traffic")
	}
	t.Log("真实内核", svc.View().Version, "连接", len(svc.View().Connections), "上传", svc.View().Upload, "下载", svc.View().Download)
	snap("live")
	run(func() { click("切换深色") })
	snap("live-dark")
	run(func() { click("切换浅色") })
	click("代理节点")
	snap("live-nodes")
	click("活动连接")
	snap("live-connections")
	started := svc.View().Start
	click("系统设置")
	if svc.View().CompactDensity {
		t.Fatal("density should default to comfortable")
	}
	run(func() { click("紧凑") })
	if v := svc.View(); !v.CompactDensity || v.CompactSidebar || !v.FloatingCanvas || v.Start != started {
		t.Fatal("density did not change independently while connected")
	}
	if v := svc.View(); v.FontSize != 14 || v.UIFont != "" {
		t.Fatal("expected the system font at 14 px")
	}
	run(func() { click("增大字号") })
	if svc.View().FontSize != 15 || !view.HasText("15 px") {
		t.Fatal("font size was not applied")
	}
	fonts := a.interfaceFonts()
	if len(fonts) < 2 {
		t.Fatal("no installed interface fonts found")
	}
	family := fonts[1]
	for _, name := range fonts {
		if name == "Georgia" {
			family = name
			break
		}
	}
	click("选择界面字体")
	snap("font-picker")
	view.Key(ui.Cmd, ui.KeyA)
	view.Type(family)
	run(func() { view.Key(0, ui.KeyEnter) })
	if v := svc.View(); v.UIFont != family || v.Start != started || !v.CompactDensity {
		t.Fatal("changing type preferences affected the current session")
	}
	snap("font-selected")
	click("返回工作台")
	if a.Page != 3 {
		t.Fatal("density change lost the connections page")
	}
	run(func() { click("关闭连接") })
	wait(func(v client.Snapshot) bool { return len(v.Connections) == 1 })
	run(func() { click("关闭全部") })
	wait(func(v client.Snapshot) bool { return len(v.Connections) == 0 })
	click("订阅管理")
	click("本机回环验证")
	click("使用此订阅")
	if !a.opened || a.modal != "switch" {
		t.Fatal("missing confirmation")
	}
	run(func() { click("切换并重连") })
	if svc.View().Active != fileID || !svc.View().Online() || len(svc.View().Favorites) > 0 {
		t.Fatal("wrong active subscription")
	}
	dial("one")
	click("连接概览")
	run(func() { click("断开连接") })
	click("订阅管理")
	click(remote.Name)
	run(func() { click("使用此订阅") })
	click("订阅管理")
	run(func() { click("全部更新") })
	click("运行日志")
	run(func() { click("清空日志") })
	if len(svc.View().Events) > 0 {
		t.Fatal("events retained")
	}
	click("系统设置")
	if !svc.View().FloatingCanvas {
		t.Fatal("floating canvas should be enabled by default")
	}
	run(func() { click("悬浮卡片布局") })
	if svc.View().FloatingCanvas || a.Page != settingsPage || a.prefs.tab != appearanceTab {
		t.Fatal("layout did not switch in place")
	}
	run(func() { click("仅图标") })
	run(func() { click("5 分钟") })
	run(func() { click("减少动态效果") })
	click("订阅更新")
	run(func() { click("每天更新订阅") })
	if !view.HasText("已保存") {
		t.Fatal("settings save feedback missing", view.Texts())
	}
	click("返回工作台")
	if !a.collapsed || !a.longRange || a.Page != 4 {
		t.Fatal("workspace did not apply preferences")
	}
	svc.Close()
	svc = client.New(root, path, key, nil)
	a = &App{Backend: svc}
	view = ui.NewTester(a.View, 1192, 778)
	wait(ready)
	v := svc.View()
	if !a.collapsed || !a.longRange || !v.ReduceMotion || !v.Daily || v.FloatingCanvas || !v.CompactDensity || v.FontSize != 15 || v.UIFont != family {
		t.Fatal("settings were not restored")
	}
	if v.Online() || v.Port != mixed || len(v.Favorites) != 2 || len(v.Groups) == 0 || v.Groups[0].Now != "回环一号" {
		t.Fatal("persistence failed", strconv.Itoa(v.Port))
	}
	click("系统设置")
	run(func() { view.Key(ui.Cmd, ui.Key0) })
	click("选择界面字体")
	run(func() { click(systemFontLabel) })
	if v := svc.View(); v.UIFont != "" || v.FontSize != 14 {
		t.Fatal("font preferences did not reset")
	}
	run(func() { click("舒适") })
	if v := svc.View(); v.CompactDensity || !v.CompactSidebar || v.FloatingCanvas {
		t.Fatal("restoring comfortable density changed other preferences")
	}
	run(func() { click("悬浮卡片布局") })
	if !svc.View().FloatingCanvas {
		t.Fatal("could not re-enable floating layout")
	}
}
