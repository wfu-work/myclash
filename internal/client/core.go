package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"myclash/internal/insight"
)

type Node struct {
	Name, Kind string
	Delay      int
}
type Group struct {
	Name, Kind, Now string
	Nodes           []Node
}
type Connection struct {
	Process, IP                   string
	Start, Sampled, Closed        time.Time
	UpRate, DownRate              int64
	ID, Host, Network, Rule, Exit string
	Upload, Download              int64
}
type Sample struct {
	Up, Down int64
	At       time.Time
}
type Stats struct {
	Upload, Download int64
	Connections      []Connection
}
type core struct {
	primary      string
	pipe         io.WriteCloser
	cmd          *exec.Cmd
	done         chan struct{}
	addr, secret string
	http         *http.Client
}

// Resolve a bundled or explicitly supplied executable, never a subscription path.
func CorePath() string {
	if x := os.Getenv("MYCLASH_CORE"); filepath.IsAbs(x) {
		return x
	}
	exe, _ := os.Executable()
	for _, x := range []string{filepath.Join(filepath.Dir(exe), "mihomo"), "/opt/homebrew/bin/mihomo", "/usr/local/bin/mihomo", "/usr/bin/mihomo"} {
		if i, e := os.Stat(x); e == nil && i.Mode().IsRegular() && i.Mode()&0111 != 0 {
			return x
		}
	}
	if x, e := exec.LookPath("mihomo"); e == nil {
		return x
	}
	return ""
}

var geoAssets = []struct {
	name string
	alt  string
}{
	{name: "geoip.metadb"},
	{name: "GeoSite.dat", alt: "geosite.dat"},
	{name: "ASN.mmdb", alt: "GeoLite2-ASN.mmdb"},
}

func sharedGeoDir(dir string) string {
	parent := filepath.Dir(dir)
	if filepath.Base(parent) == "core" {
		return filepath.Join(filepath.Dir(parent), "geo")
	}
	return ""
}

func linkOrCopyFile(src, dst string) error {
	st, err := os.Stat(src)
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 {
		return errors.New("invalid geo source")
	}
	if cur, err := os.Stat(dst); err == nil && cur.Mode().IsRegular() && cur.Size() > 0 {
		return nil
	}
	_ = os.Remove(dst)
	if os.Link(src, dst) == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".geo-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = io.Copy(tmp, in); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp.Name(), 0600); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}

// Seed each isolated profile directory with Geo databases from the shared
// cache or the core binary's directory so validation and startup do not block
// on unproxied GitHub downloads.
func prepareGeo(corePath, dir string) {
	geoDir := sharedGeoDir(dir)
	var dirs []string
	if geoDir != "" {
		dirs = append(dirs, geoDir)
	}
	if corePath != "" {
		dirs = append(dirs, filepath.Dir(corePath))
	}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	for _, asset := range geoAssets {
		dst := filepath.Join(dir, asset.name)
		if i, e := os.Stat(dst); e == nil && i.Mode().IsRegular() && i.Size() > 0 {
			continue
		}
		for _, d := range dirs {
			candidates := []string{filepath.Join(d, asset.name)}
			if asset.alt != "" {
				candidates = append(candidates, filepath.Join(d, asset.alt))
			}
			seeded := false
			for _, src := range candidates {
				if i, e := os.Stat(src); e == nil && i.Mode().IsRegular() && i.Size() > 0 {
					if geoDir != "" && d != geoDir && os.MkdirAll(geoDir, 0700) == nil {
						_ = linkOrCopyFile(src, filepath.Join(geoDir, asset.name))
					}
					if linkOrCopyFile(src, dst) == nil {
						seeded = true
						break
					}
				}
			}
			if seeded {
				break
			}
		}
	}
}

func retainGeo(dir string) {
	geoDir := sharedGeoDir(dir)
	if geoDir == "" {
		return
	}
	for _, asset := range geoAssets {
		src := filepath.Join(dir, asset.name)
		if i, e := os.Stat(src); e == nil && i.Mode().IsRegular() && i.Size() > 0 {
			if os.MkdirAll(geoDir, 0700) == nil {
				_ = linkOrCopyFile(src, filepath.Join(geoDir, asset.name))
			}
		}
	}
}

func command(ctx context.Context, path, dir string, b []byte, test bool) (*exec.Cmd, error) {
	if path == "" {
		return nil, errors.New("未找到 Mihomo，请使用带内核的安装包或指定 MYCLASH_CORE")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, errors.New("无法创建内核运行目录")
	}
	prepareGeo(path, dir)
	// Mihomo accepts "-" on all platforms, including Windows. Keep the
	// subscription and controller secret off disk even if the process dies.
	args := []string{"-d", dir, "-f", "-"}
	if test {
		args = append(args, "-t")
	}
	cmd := exec.CommandContext(ctx, path, args...)
	configureCoreCommand(cmd)
	cmd.Stdin = bytes.NewReader(b)
	cmd.Dir = dir
	return cmd, nil
}

func validate(ctx context.Context, path, dir string, a *account) error {
	data, n, e := config(*a, "rule", 7890, "127.0.0.1:9090", token(24), "", false)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	cmd, e := command(ctx, path, dir, data, true)
	if e != nil {
		return e
	}
	if e = cmd.Run(); e != nil {
		retainGeo(dir)
		if ctx.Err() != nil {
			return errors.New("校验超时，请检查网络与规则集下载地址")
		}
		return errors.New("Mihomo 校验未通过，请检查节点、规则和 Geo 数据是否可用")
	}
	retainGeo(dir)
	a.Nodes = n
	a.indexNodes()
	var routing struct {
		Groups []struct{ Name, Type string } `yaml:"proxy-groups"`
	}
	if yaml.Unmarshal(data, &routing) == nil {
		for _, g := range routing.Groups {
			if g.Type == "select" {
				a.Primary = g.Name
				break
			}
		}
	}
	return nil
}

// Mihomo needs both protocols on the mixed port. Keep the TCP listener
// reserved while picking a distinct controller port. Port 0 is for testing
// without a connection and can be retried if only UDP is already in use.
func corePorts(port int) (int, string, error) {
	for range 8 {
		tcp, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
		if err != nil {
			if port == 0 {
				break
			}
			return 0, "", fmt.Errorf("TCP 端口 %d 不可用，请在设置中更换", port)
		}
		udp, err := net.ListenPacket("udp4", tcp.Addr().String())
		if err != nil {
			tcp.Close()
			if port == 0 {
				continue
			}
			return 0, "", fmt.Errorf("UDP 端口 %d 不可用，请在设置中更换", port)
		}
		defer tcp.Close()
		defer udp.Close()
		ctrl, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return 0, "", errors.New("无法分配本地控制端口")
		}
		defer ctrl.Close()
		return tcp.Addr().(*net.TCPAddr).Port, ctrl.Addr().String(), nil
	}
	return 0, "", errors.New("无法分配临时测速端口")
}

func startCore(parent context.Context, path, dir string, a account, s Settings, iface string, ownTun bool) (*core, error) {
	port, addr, e := corePorts(s.Port)
	if e != nil {
		return nil, e
	}
	mixed := "127.0.0.1:" + strconv.Itoa(port)
	c := &core{primary: a.Primary, addr: "http://" + addr, secret: token(32), done: make(chan struct{}), http: &http.Client{Timeout: 7 * time.Second, Transport: &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 4}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	b, _, e := config(a, s.Mode, port, addr, c.secret, iface, ownTun)
	if e != nil {
		return nil, e
	}
	if e = c.launch(path, dir, b); e != nil {
		return nil, errors.New("无法启动内核监护进程")
	}
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	defer cancel()
	ready := false
	defer func() {
		if !ready {
			c.stop()
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil, errors.New("启动超时，请检查网络与配置")
		case <-c.done:
			return nil, errors.New("内核退出，请重新校验订阅与规则资源")
		case <-time.After(100 * time.Millisecond):
		}
		var conf struct {
			Mixed int `json:"mixed-port"`
		}
		if c.request(ctx, "GET", "/configs", nil, &conf) != nil || conf.Mixed != port {
			continue
		}
		conn, e := net.DialTimeout("tcp", mixed, time.Second)
		if e != nil {
			continue
		}
		conn.SetDeadline(time.Now().Add(time.Second))
		var res [2]byte
		_, e = conn.Write([]byte{5, 1, 0})
		if e == nil {
			_, e = io.ReadFull(conn, res[:])
		}
		conn.Close()
		if e != nil || res != [2]byte{5, 0} {
			return nil, errors.New("本机 SOCKS 握手失败，请检查端口")
		}
		break
	}
	ready = true
	return c, nil
}

func (c *core) stop() {
	c.http.CloseIdleConnections()
	select {
	case <-c.done:
		return
	default:
	}
	_, _ = c.pipe.Write([]byte("Q"))
	_ = c.pipe.Close()
	select {
	case <-c.done:
	case <-time.After(4 * time.Second):
		_ = c.cmd.Process.Kill()
		<-c.done
	}
}

func (c *core) request(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, e := json.Marshal(in)
		if e != nil {
			return e
		}
		body = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, c.addr+path, body)
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+c.secret)
	req.Header.Set("Content-Type", "application/json")
	r, e := c.http.Do(req)
	if e != nil {
		return errors.New("无法连接本地内核")
	}
	defer r.Body.Close()
	if r.StatusCode == 504 && strings.Contains(path, "/delay?") {
		return errTimeout
	}
	if r.StatusCode/100 != 2 {
		return fmt.Errorf("内核拒绝操作（HTTP %d）", r.StatusCode)
	}
	if out == nil {
		io.Copy(io.Discard, io.LimitReader(r.Body, 4096))
		return nil
	}
	if e = json.NewDecoder(io.LimitReader(r.Body, 24<<20)).Decode(out); e != nil {
		return errors.New("内核数据不完整")
	}
	return nil
}

func (c *core) groups(ctx context.Context, mode string) ([]Group, error) {
	type proxyEntry struct {
		Type, Now string
		All       []string
		History   []struct{ Delay int }
	}
	var out struct {
		Proxies map[string]proxyEntry
	}
	if e := c.request(ctx, "GET", "/proxies", nil, &out); e != nil {
		return nil, e
	}
	groups := []Group{}
	for name, p := range out.Proxies {
		if len(p.All) == 0 {
			continue
		}
		g := Group{Name: name, Kind: p.Type, Now: p.Now}
		for _, item := range p.All {
			child := out.Proxies[item]
			delay := 0
			if n := len(child.History); n > 0 {
				delay = child.History[n-1].Delay
				if delay == 0 {
					delay = -1
				}
			}
			g.Nodes = append(g.Nodes, Node{item, child.Type, delay})
		}
		groups = append(groups, g)
	}
	rank := func(g Group) int {
		if g.Name == "GLOBAL" {
			if mode == "global" {
				return -1
			}
			return 2
		}
		if g.Name == c.primary && mode != "global" {
			return -1
		}
		if g.Kind == "Selector" {
			return 0
		}
		return 1
	}
	sort.Slice(groups, func(i, j int) bool {
		a, b := groups[i], groups[j]
		if rank(a) != rank(b) {
			return rank(a) < rank(b)
		}
		return a.Name < b.Name
	})
	return deriveSubGroupDelays(groups), nil
}

func (c *core) choose(ctx context.Context, group, node string) error {
	return c.request(ctx, "PUT", "/proxies/"+url.PathEscape(group), map[string]string{"name": node}, nil)
}
func (c *core) mode(ctx context.Context, m string) error {
	return c.request(ctx, "PATCH", "/configs", map[string]string{"mode": m}, nil)
}

// Match Clash Verge's default target for manual node and group probes.
const defaultDelayURL = insight.DefaultTarget

var errTimeout = errors.New("节点测速超时")

func (c *core) test(ctx context.Context, node string) (int, error) {
	return c.testAt(ctx, node, defaultDelayURL)
}
func (c *core) testAt(ctx context.Context, node, target string) (int, error) {
	var result struct{ Delay int }
	query := url.Values{"url": {target}, "timeout": {"5000"}}
	err := c.request(ctx, "GET", "/proxies/"+url.PathEscape(node)+"/delay?"+query.Encode(), nil, &result)
	if errors.Is(err, errTimeout) {
		return -1, errTimeout
	}
	if err != nil || result.Delay <= 0 {
		return -2, errors.New("节点测速失败，请检查网络或更换节点")
	}
	return result.Delay, nil
}
func (c *core) testGroup(ctx context.Context, group string) (int, error) {
	return c.testGroupAt(ctx, group, defaultDelayURL)
}
func (c *core) testGroupAt(ctx context.Context, group, target string) (int, error) {
	var delays map[string]int
	query := url.Values{"url": {target}, "timeout": {"5000"}}
	err := c.request(ctx, "GET", "/group/"+url.PathEscape(group)+"/delay?"+query.Encode(), nil, &delays)
	if errors.Is(err, errTimeout) {
		return -1, errTimeout
	}
	if err != nil || len(delays) == 0 {
		return -2, errors.New("节点测速失败，请检查网络或更换节点")
	}
	groups, err := c.groups(ctx, "rule")
	if err != nil {
		return -2, err
	}
	for _, g := range groups {
		if g.Name == group && g.Now != "" {
			if d := delays[g.Now]; d > 0 {
				return d, nil
			}
			return -2, errors.New("当前选中节点测速失败，请检查网络或更换节点")
		}
	}
	best := 0
	for _, d := range delays {
		if d > 0 && (best == 0 || d < best) {
			best = d
		}
	}
	if best <= 0 {
		return -2, errors.New("节点测速失败，请检查网络或更换节点")
	}
	return best, nil
}

func (c *core) stats(ctx context.Context) (Stats, error) {
	var data struct {
		UploadTotal, DownloadTotal int64
		Connections                []struct {
			ID, Rule, RulePayload string
			Start                 time.Time
			Upload, Download      int64
			Chains                []string
			Metadata              struct {
				Host, DestinationIP, Network, Process, SniffHost string
				DestinationPort                                  json.RawMessage
			}
		}
	}
	if e := c.request(ctx, "GET", "/connections", nil, &data); e != nil {
		return Stats{}, e
	}
	out := Stats{Upload: data.UploadTotal, Download: data.DownloadTotal}
	for _, v := range data.Connections {
		host := v.Metadata.Host
		if host == "" {
			host = v.Metadata.SniffHost
		}
		if host == "" {
			host = v.Metadata.DestinationIP
		}
		if port := strings.Trim(string(v.Metadata.DestinationPort), `"`); port != "" && port != "0" && port != "null" {
			host = net.JoinHostPort(host, port)
		}
		if v.RulePayload != "" {
			v.Rule += "(" + v.RulePayload + ")"
		}
		out.Connections = append(out.Connections, Connection{ID: v.ID, Host: host, Network: strings.ToUpper(v.Metadata.Network), Rule: v.Rule, Exit: strings.Join(v.Chains, " ← "), Upload: v.Upload, Download: v.Download, Process: v.Metadata.Process, IP: v.Metadata.DestinationIP, Start: v.Start})
	}
	return out, nil
}
