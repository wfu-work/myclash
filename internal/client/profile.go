// Package client owns subscriptions, the local core process and its control API.
package client

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"myclash/internal/insight"
)

const maxProfile = 8 << 20

type Profile struct {
	ID, Name, Origin    string
	Updated             time.Time
	Used, Total, Expire int64
	Nodes               int
	Remote              bool
}
type account struct {
	Scenes    []insight.Scene
	Failover  insight.Failover
	Overrides insight.Overrides
	Previous  *insight.Overrides
	Primary   string
	Favorites []string
	catalog   []Group
	Profile
	Source  string
	Data    []byte
	Choices map[string]string
}

func token(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func quota(header string, p *Profile) {
	for part := range strings.SplitSeq(header, ";") {
		key, val, _ := strings.Cut(strings.TrimSpace(part), "=")
		n, e := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		if e != nil || n < 0 || n > 1<<61 {
			continue
		}
		switch strings.TrimSpace(key) {
		case "upload", "download":
			p.Used += n
		case "total":
			p.Total = n
		case "expire":
			p.Expire = n
		}
	}
}

func httpsURL(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

func readProfile(ctx context.Context, src string, local bool, transport http.RoundTripper) (account, error) {
	src = strings.TrimSpace(src)
	a := account{Profile: Profile{ID: token(12), Remote: !local, Updated: time.Now()}, Source: src, Choices: map[string]string{}}
	var body io.ReadCloser
	if local {
		f, e := os.Open(src)
		if e != nil {
			return a, errors.New("无法读取所选的配置文件")
		}
		info, e := f.Stat()
		if e != nil || !info.Mode().IsRegular() {
			f.Close()
			return a, errors.New("请选择普通 YAML 文件")
		}
		body = f
		a.Origin = "本地文件"
		a.Name = strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	} else {
		if !httpsURL(src) {
			return a, errors.New("请输入完整的 HTTPS 订阅地址")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
		if err != nil {
			return a, errors.New("订阅地址格式错误")
		}
		req.Header.Set("User-Agent", "clash.meta/myclash")
		h := http.Client{Timeout: 20 * time.Second, Transport: transport, CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 4 || !httpsURL(r.URL.String()) {
				return errors.New("redirect")
			}
			r.Header.Del("Referer")
			return nil
		}}
		resp, e := h.Do(req)
		if e != nil {
			return a, errors.New("订阅下载失败，请检查网络、证书或订阅地址")
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			return a, fmt.Errorf("订阅服务器返回 HTTP %d，请检查订阅是否有效", resp.StatusCode)
		}
		body = resp.Body
		a.Origin = req.URL.Hostname()
		a.Name = a.Origin
		quota(resp.Header.Get("Subscription-Userinfo"), &a.Profile)
	}
	defer body.Close()
	b, e := io.ReadAll(io.LimitReader(body, maxProfile+1))
	if e != nil || len(b) == 0 || len(b) > maxProfile {
		return a, errors.New("配置为空、读取失败或超过 8 MiB")
	}
	a.Data = b
	return a, nil
}

type object = map[string]any

func isLoopbackServer(v any) bool {
	s, _ := v.(string)
	s = strings.TrimSpace(strings.ToLower(s))
	return s == "127.0.0.1" || s == "::1" || s == "localhost"
}

// Rebuild from a positive list. In particular, never let a remote profile
// choose a controller, auxiliary listeners, executable hooks or a TUN device.
func config(a account, mode string, port int, addr, secret, iface string, ownTun bool) ([]byte, int, error) {
	var raw object
	if err := yaml.Unmarshal(a.Data, &raw); err != nil || raw == nil {
		return nil, 0, errors.New("无法解析配置，请使用 Clash / Mihomo YAML 订阅")
	}
	out := object{
		"mode": mode, "log-level": "warning", "allow-lan": false, "bind-address": "127.0.0.1",
		"mixed-port": port, "external-controller": addr, "secret": secret,
		// Measure the second request on a warm connection in both live and temporary cores.
		"unified-delay": true, "find-process-mode": "always",
		"profile": object{"store-selected": false, "store-fake-ip": false},
	}
	for _, k := range []string{"proxies", "proxy-groups", "rules", "sub-rules", "proxy-providers", "rule-providers", "hosts", "ipv6", "dns", "sniffer"} {
		if v, ok := raw[k]; ok {
			out[k] = v
		}
	}
	for _, key := range []string{"dns", "proxy-providers", "rule-providers"} {
		if v := out[key]; v != nil {
			if _, ok := v.(object); !ok {
				return nil, 0, errors.New("DNS 或集合配置的字段格式错误")
			}
		}
	}
	if dns, ok := out["dns"].(object); ok {
		delete(dns, "listen")
	}
	proxies, _ := out["proxies"].([]any)
	providers, _ := out["proxy-providers"].(object)
	if len(proxies)+len(providers) == 0 {
		return nil, 0, errors.New("没有可用的代理节点，请确认订阅格式为 Clash YAML")
	}
	for _, key := range []string{"proxy-providers", "rule-providers"} {
		entries, _ := out[key].(object)
		for name, entry := range entries {
			val, ok := entry.(object)
			if !ok {
				return nil, 0, errors.New("代理或规则集合格式错误")
			}
			delete(val, "path")
			switch val["type"] {
			case "inline":
			case "http":
				u, _ := val["url"].(string)
				if !httpsURL(u) {
					return nil, 0, errors.New("远程代理和规则集合必须使用 HTTPS")
				}
				hash := sha256.Sum256([]byte(key + name + u))
				val["path"] = fmt.Sprintf("./cache/%x", hash[:16])
			default:
				return nil, 0, errors.New("仅支持 HTTPS 和内联的代理或规则集合")
			}
		}
	}
	groups, _ := out["proxy-groups"].([]any)
	var fallback string
	if len(groups) == 0 {
		fallback = "myclash"
		out["proxy-groups"] = []object{{"name": fallback, "type": "select", "include-all": true}}
	} else if g, ok := groups[0].(object); ok {
		fallback, _ = g["name"].(string)
	}
	if rules, _ := out["rules"].([]any); len(rules) == 0 {
		if fallback == "" {
			return nil, 0, errors.New("代理组缺少名称")
		}
		out["rules"] = []string{"MATCH," + fallback}
	}
	if iface != "" {
		out["interface-name"] = iface
		if ownTun {
			// Avoid resolving the local core's own destinations through the relay.
			out["dns"] = object{"enable": true, "ipv6": false, "enhanced-mode": "redir-host", "nameserver": []string{"https://1.1.1.1/dns-query", "https://8.8.8.8/dns-query"}}
		}
		lo := "lo0"
		if runtime.GOOS == "linux" && !strings.HasPrefix(iface, "en") {
			lo = "lo"
		}
		for _, v := range proxies {
			if p, ok := v.(object); ok {
				if isLoopbackServer(p["server"]) && !(runtime.GOOS == "windows" && ownTun) {
					p["interface-name"] = lo
				} else {
					delete(p, "interface-name")
				}
			}
		}
	}
	var names []string
	for _, value := range groups {
		if g, ok := value.(object); ok {
			if name, ok := g["name"].(string); ok {
				names = append(names, name)
			}
		}
	}
	if len(groups) == 0 {
		names = []string{fallback}
	}
	if e := a.Overrides.Apply(out, names); e != nil {
		return nil, 0, e
	}
	b, e := yaml.Marshal(out)
	if e != nil {
		return nil, 0, errors.New("配置转换失败")
	}
	return b, len(proxies), nil
}
