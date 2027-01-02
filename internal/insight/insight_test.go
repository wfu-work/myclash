package insight

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestPrependRulesAndOverrideFinal(t *testing.T) {
	base := map[string]any{"rules": []any{"DOMAIN,example.com,REJECT", "MATCH,DIRECT"}, "dns": map[string]any{"ipv6": false}}
	o := Overrides{Final: "Manual", DNS: "1.1.1.1"}
	o, e := o.Put(-1, Rule{Domain: "Example.COM.", Target: "DIRECT", Suffix: true})
	if e != nil {
		t.Fatal(e)
	}
	o, e = o.Put(-1, Rule{Domain: "example.com", Target: "Manual", Suffix: true})
	if e != nil || len(o.Rules) != 1 {
		t.Fatal(o, e)
	}
	o, e = o.Put(-1, Rule{Domain: "off.example", Target: "old", Disabled: true})
	if e != nil {
		t.Fatal(e)
	}
	if err := o.Apply(base, []string{"Manual"}); err != nil {
		t.Fatal(err)
	}
	want := []any{"DOMAIN-SUFFIX,example.com,Manual", "DOMAIN,example.com,REJECT", "MATCH,Manual"}
	if !reflect.DeepEqual(base["rules"], want) {
		t.Fatal(base)
	}
	dns := base["dns"].(map[string]any)
	if dns["ipv6"] != false || !reflect.DeepEqual(dns["nameserver"], []string{"https://1.1.1.1/dns-query"}) {
		t.Fatal(dns)
	}
	if o.Apply(map[string]any{}, nil) == nil {
		t.Fatal("missing group silently accepted")
	}
	for _, name := range []string{"", "a b", "a,REJECT", "10.0.0.1", "a/b", "a..com", "a:123", "*.example", "a\nMATCH,X"} {
		if _, err := Domain(name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
}

func TestTargetsAndBoundedHistory(t *testing.T) {
	if v, e := URL("example.com/a"); e != nil || v != "https://example.com/a" {
		t.Fatal(v, e)
	}
	for _, raw := range []string{"https://user:pass@example.com/", "file:///tmp/test", "https://example.com:99999", "https://example.org/?secret=1", ""} {
		if _, e := URL(raw); e == nil {
			t.Error(raw)
		}
	}
	var h []Reading
	for i := range 15 {
		h = Add(h, i, int64(i))
	}
	if len(h) != 10 || h[0].MS != 14 || h[9].Round != 5 {
		t.Fatal(h)
	}
}

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

func TestDiagnosisObservations(t *testing.T) {
	mock := transport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ip=203.0.113.15\nloc=HK\n"))}, nil
	})
	p := probe{"直连 IPv4", "https://example.invalid/", true, true}
	if got := p.run(t.Context(), mock); !got.OK || got.Value != "203.0.113.15 · HK" {
		t.Fatal(got)
	}
	p.name = "直连 IPv6"
	if p.run(t.Context(), mock).OK {
		t.Fatal("wrong address family accepted")
	}
	// No outbound connections. Reject all HTTPS CONNECT requests and respond
	// to the custom host only if it reaches the configured loopback proxy.
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.Host == "example.invalid" {
			w.WriteHeader(403)
			return
		}
		w.WriteHeader(502)
	}))
	defer proxy.Close()
	port := proxy.Listener.Addr().(*net.TCPAddr).Port
	report, err := Diagnose(t.Context(), port, nil, "http://example.invalid")
	if err != nil || len(report.Results) != 12 || !report.Results[0].OK || report.Results[1].OK || report.Results[11].OK || !strings.HasPrefix(report.Results[11].Value, "HTTP 403") {
		t.Fatal(report, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Diagnose(ctx, port, nil, ""); err == nil {
		t.Fatal("cancelled report")
	}
}
