package insight

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Result struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	OK    bool   `json:"ok"`
}

type Report struct {
	Advice  string   `json:"advice"`
	At      int64    `json:"at"`
	Results []Result `json:"results"`
}

type probe struct {
	name, target  string
	direct, trace bool
}

func Diagnose(ctx context.Context, port int, direct *net.Dialer, custom string) (Report, error) {
	checks := []probe{}
	for i, host := range []string{"1.1.1.1", "[2606:4700:4700::1111]"} {
		family := []string{"IPv4", "IPv6"}[i]
		endpoint := "https://" + host + "/cdn-cgi/trace"
		checks = append(checks, probe{"直连 " + family, endpoint, true, true}, probe{"当前路由 " + family, endpoint, false, true})
	}
	for _, site := range []struct{ name, url string }{
		{"Google", "https://www.google.com/generate_204"}, {"GitHub", "https://github.com/"}, {"YouTube", "https://www.youtube.com/"},
		{"ChatGPT", "https://chatgpt.com/"}, {"Claude", "https://claude.ai/"}, {"Apple", "https://www.apple.com/"},
	} {
		checks = append(checks, probe{site.name, site.url, false, false})
	}
	if strings.TrimSpace(custom) != "" {
		u, e := URL(custom)
		if e != nil {
			return Report{}, e
		}
		v, _ := url.Parse(u)
		checks = append(checks, probe{v.Hostname(), u, false, false})
	}
	addr := "127.0.0.1:" + strconv.Itoa(port)
	proxy := &url.URL{Scheme: "http", Host: addr}
	report := Report{At: time.Now().UnixMilli(), Results: make([]Result, len(checks)+1)}
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", addr)
	report.Results[0] = Result{"本地代理端口", "无法连接", false}
	if err == nil {
		conn.Close()
		report.Results[0] = Result{"本地代理端口", addr + " · 可连接", true}
	}
	var wg sync.WaitGroup
	for i, check := range checks {
		wg.Go(func() {
			t := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 64 << 10}
			if check.direct {
				if direct == nil {
					report.Results[i+1] = Result{check.name, "无法确认直连路径", false}
					return
				}
				t.DialContext = direct.DialContext
			} else {
				t.Proxy = http.ProxyURL(proxy)
			}
			report.Results[i+1] = check.run(ctx, t)
		})
	}
	wg.Wait()
	report.Advice = explain(report.Results)
	return report, ctx.Err()
}

func (p probe) run(ctx context.Context, transport http.RoundTripper) Result {
	r := Result{Name: p.name}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.target, nil)
	if err != nil {
		r.Value = "地址无效"
		return r
	}
	client := http.Client{Transport: transport, Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	start := time.Now()
	resp, err := client.Do(req)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		var ne net.Error
		r.Value = "连接失败"
		if errors.As(err, &ne) && ne.Timeout() {
			r.Value = "超时"
		}
		return r
	}
	defer resp.Body.Close()
	r.Value = fmt.Sprintf("HTTP %d · %d ms", resp.StatusCode, ms)
	r.OK = resp.StatusCode >= 200 && resp.StatusCode < 400
	if !p.trace || resp.StatusCode != 200 {
		if p.trace {
			r.OK = false
		}
		return r
	}
	r.OK = false
	r.Value = "未获得有效 IP"
	b, e := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if e != nil {
		return r
	}
	var location string
	for l := range strings.SplitSeq(string(b), "\n") {
		k, v, _ := strings.Cut(l, "=")
		if k == "ip" {
			if a, e := netip.ParseAddr(strings.TrimSpace(v)); e == nil && a.Is4() == strings.HasSuffix(p.name, "IPv4") && a.IsGlobalUnicast() && !a.IsPrivate() {
				r.Value = a.String()
				r.OK = true
			}
		}
		if k == "loc" && len(v) == 2 && strings.Trim(v, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") == "" {
			location = v
		}
	}
	if r.OK && location != "" {
		r.Value += " · " + location
	}
	return r
}

// A probe describes the observed path. It cannot prove that an account
// can use a service, or identify a failure's cause from a single response.
func explain(rows []Result) string {
	if len(rows) < 6 {
		return "检测尚未完成"
	}
	if !rows[0].OK {
		return "本地代理端口无响应，请先检查内核状态和端口占用。"
	}
	direct, routed := rows[1].OK || rows[3].OK, rows[2].OK || rows[4].OK
	responses := 0
	for _, r := range rows[5:] {
		if r.OK {
			responses++
		}
	}
	switch {
	case !direct && !routed && responses == 0:
		return "未获得出口或成功的网站响应，请先检查本机网络和 DNS。"
	case direct && !routed && responses == 0:
		return "直连可查询出口，当前路由未测通。请检查分流规则或更换节点重试。"
	case !routed:
		return "未获得当前路由的出口 IP，请结合下方网站响应判断连通性。"
	case responses < len(rows)-5:
		return "部分网站未返回成功响应。可在活动连接中查看命中规则和出口。"
	default:
		return "本地端口可连接，测试网站均有成功响应。"
	}
}
