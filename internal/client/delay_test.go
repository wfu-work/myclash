package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"myclash/internal/network"
)

func TestDelayGroupAndCancel(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" || r.URL.Query().Get("timeout") != "5000" {
			t.Error("invalid API request")
		}
		calls.Add(1)
		if strings.Contains(r.URL.Path, "slow") {
			<-r.Context().Done()
			return
		}
		if strings.Contains(r.URL.Path, "dead") {
			http.Error(w, "timeout", 504)
			return
		}
		fmt.Fprint(w, `{"delay":20}`)
	}))
	defer server.Close()
	s := Service{core: &core{addr: server.URL, http: server.Client(), secret: "test", done: make(chan struct{})}, proxy: network.New(t.TempDir())}
	original := []Node{{Name: "hk"}, {Name: "dead"}, {Name: "DIRECT"}}
	s.state.Groups = []Group{{Name: "group", Nodes: original}}
	msg, e := s.batch(t.Context(), "group")
	if e != nil || !strings.Contains(msg, "1 / 2") || calls.Load() != 2 || original[0].Delay != 0 || s.state.Groups[0].Nodes[1].Delay != -1 {
		t.Fatal(e, msg)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	s.state.Groups = []Group{{Name: "group", Nodes: []Node{{Name: "slow"}}}}
	if _, e = s.batch(ctx, "group"); e == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestSubGroupDelayResolutionAndTest(t *testing.T) {
	nowNode := "hk"
	hkDelay := 0
	var groupCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/delay") && r.URL.Query().Get("url") != "http://cp.cloudflare.com/generate_204" {
			t.Errorf("unexpected delay target for %s: %q", r.URL.Path, r.URL.Query().Get("url"))
		}
		switch {
		case r.URL.Path == "/proxies":
			fmt.Fprintf(w, `{"proxies":{
				"主组":{"type":"Selector","now":"自动测速","all":["自动测速","hk","DIRECT"]},
				"自动测速":{"type":"URLTest","now":%q,"all":["hk"],"history":[]},
				"hk":{"type":"Vless","history":[{"delay":%d}]},
				"DIRECT":{"type":"Direct","history":[]}
			}}`, nowNode, hkDelay)
		case r.URL.Path == "/group/自动测速/delay":
			groupCalls.Add(1)
			hkDelay = 188
			fmt.Fprint(w, `{"hk":188}`)
		case r.URL.Path == "/proxies/hk/delay":
			hkDelay = 166
			fmt.Fprint(w, `{"delay":166}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := &core{primary: "主组", addr: srv.URL, http: srv.Client(), secret: "s", done: make(chan struct{})}
	if d, err := c.testGroup(t.Context(), "自动测速"); err != nil || d != 188 {
		t.Fatalf("expected subgroup delay 188, got %d (%v)", d, err)
	}
	groups, err := c.groups(t.Context(), "rule")
	if err != nil || len(groups) == 0 {
		t.Fatal(err)
	}
	var autoDelay int
	for _, n := range groups[0].Nodes {
		if n.Name == "自动测速" {
			autoDelay = n.Delay
		}
	}
	if autoDelay != 188 {
		t.Fatalf("expected URLTest subgroup to resolve Now delay 188, got %d", autoDelay)
	}

	s := Service{core: c, proxy: network.New(t.TempDir()), disk: store{dir: t.TempDir()}}
	s.state.Groups = groups
	// An explicit group test still uses Mihomo's group delay endpoint.
	if _, err := s.act(t.Context(), Action{Op: "test", Value: "自动测速"}); err != nil || groupCalls.Load() != 2 {
		t.Fatalf("explicit group test: %v, group calls %d", err, groupCalls.Load())
	}
	msg, err := s.batch(t.Context(), "主组")
	if err != nil || !strings.Contains(msg, "1 / 1") || groupCalls.Load() < 2 || len(s.View().Testing) != 0 {
		t.Fatalf("unexpected batch subgroup behavior: msg=%q err=%v groupCalls=%d", msg, err, groupCalls.Load())
	}
	if groupCalls.Load() != 2 || s.state.Groups[0].Nodes[0].Delay != 166 {
		t.Fatalf("batch repeated hk through the subgroup: %d calls, %+v", groupCalls.Load(), s.state.Groups)
	}
}

func TestBatchOverlappingGroups(t *testing.T) {
	var calls, running atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/proxies" {
			http.Error(w, "history unavailable", 503)
			return
		}
		calls.Add(1)
		if running.Add(1) > 6 {
			t.Error("too many concurrent probes")
		}
		defer running.Add(-1)
		time.Sleep(10 * time.Millisecond)
		fmt.Fprint(w, `{"delay":28}`)
	}))
	defer srv.Close()
	s := Service{core: &core{addr: srv.URL, http: srv.Client(), done: make(chan struct{})}, proxy: network.New(t.TempDir())}
	var nodes []Node
	for i := range 12 {
		nodes = append(nodes, Node{Name: fmt.Sprintf("node-%d", i)})
	}
	s.state.Groups = []Group{
		{Name: "main", Nodes: []Node{{Name: "A"}, {Name: "B"}, nodes[0], {Name: "DIRECT"}}},
		{Name: "A", Kind: "URLTest", Nodes: nodes[:9]},
		{Name: "B", Kind: "Selector", Now: "node-11", Nodes: nodes[5:]},
	}
	msg, err := s.batch(t.Context(), "main")
	if err != nil || !strings.Contains(msg, "12 / 12") || calls.Load() != 12 || len(s.View().Testing) != 0 {
		t.Fatalf("expected one probe per unique node, got %q, %d calls, %v", msg, calls.Load(), err)
	}
}

func TestCancelPreservesExistingDelays(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		http.Error(w, "aborted", 504)
	}))
	defer srv.Close()

	tmpDir := t.TempDir()
	s := Service{
		core:  &core{addr: srv.URL, http: srv.Client(), secret: "test", done: make(chan struct{})},
		disk:  store{dir: tmpDir},
		proxy: network.New(tmpDir),
		db:    database{Settings: Settings{Active: "p1"}},
	}
	s.recordDelay("p1", "prev_ok", 85)
	s.state.Groups = []Group{{Name: "group", Nodes: []Node{
		{Name: "prev_ok", Delay: 85},
		{Name: "untested", Delay: 0},
	}}}

	if _, err := s.batch(ctx, "group"); err == nil {
		t.Fatal("expected cancellation error")
	}
	if _, err := s.act(ctx, Action{Op: "test", Value: "prev_ok"}); err == nil {
		t.Fatal("expected cancellation error on single-node test")
	}
	g := s.state.Groups[0]
	if g.Nodes[0].Delay != 85 || g.Nodes[1].Delay != 0 || s.delays["prev_ok"] != 85 || s.delays["untested"] != 0 {
		t.Fatalf("cancelled speed test overwrote existing delays: nodes=%+v delays=%+v", g.Nodes, s.delays)
	}
}

func TestSelectorDelayFollowsSelection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/group/route/delay":
			fmt.Fprint(w, `{"other":21}`)
		case "/proxies":
			fmt.Fprint(w, `{"proxies":{
				"main":{"type":"Selector","now":"route","all":["route"]},
				"route":{"type":"Selector","now":"chosen","all":["other","chosen"],"history":[{"delay":21}]},
				"other":{"type":"Http","history":[{"delay":21}]},
				"chosen":{"type":"Http","history":[]}
			}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &core{addr: srv.URL, http: srv.Client(), primary: "main"}
	if d, err := c.testGroup(t.Context(), "route"); err == nil || d >= 0 {
		t.Errorf("reported an unselected node as available: %d, %v", d, err)
	}
	groups, err := c.groups(t.Context(), "rule")
	if err != nil {
		t.Fatal(err)
	}
	if d := groups[0].Nodes[0].Delay; d != 0 {
		t.Errorf("replayed stale delay after selection changed: %d", d)
	}
}

func TestNestedGroupDelays(t *testing.T) {
	groups := []Group{{Name: "root", Nodes: []Node{{Name: "g0", Delay: 100}}}}
	for i := range 7 {
		child := fmt.Sprintf("g%d", i+1)
		groups = append(groups, Group{Name: fmt.Sprintf("g%d", i), Kind: "Selector", Now: child, Nodes: []Node{{Name: child}}})
	}
	groups = append(groups, Group{Name: "g7", Kind: "URLTest", Now: "selected", Nodes: []Node{{Name: "fast", Delay: 15}, {Name: "selected", Delay: 32}}})
	if got := deriveSubGroupDelays(groups)[0].Nodes[0].Delay; got != 32 || groups[0].Nodes[0].Delay != 100 {
		t.Fatalf("expected selected delay through nested groups without mutating original, got %d", got)
	}
	groups[1].Nodes[0].Name, groups[1].Now = "g0", "g0"
	if got := deriveSubGroupDelays(groups)[0].Nodes[0].Delay; got != 0 {
		t.Fatalf("cycle should be unmeasured, got %d", got)
	}
}

func TestOfflineAndSubGroupBatchDelayPropagation(t *testing.T) {
	acc := account{
		Profile: Profile{ID: "p1"},
		Primary: "主组",
		Data: []byte(`proxies:
  - {name: "节点A", type: vless, server: a.example.com, port: 443}
  - {name: "节点B", type: vless, server: b.example.com, port: 443}
proxy-groups:
  - {name: "主组", type: select, proxies: ["自动测速", "节点A", "节点B"]}
  - {name: "自动测速", type: url-test, proxies: ["节点A", "节点B"]}
`),
	}
	acc.indexNodes()
	s := Service{
		proxy: network.New(t.TempDir()),
		db:    database{Settings: Settings{Active: "p1", Mode: "rule"}, Accounts: []account{acc}},
	}

	// 1. Offline incremental leaf tests must derive 自动测速 delay in 主组.
	s.recordDelay("p1", "节点A", -1)
	s.publish()
	findAuto := func(groups []Group) int {
		for _, g := range groups {
			if g.Name == "主组" {
				for _, n := range g.Nodes {
					if n.Name == "自动测速" {
						return n.Delay
					}
				}
			}
		}
		return -999
	}
	if got := findAuto(s.View().Groups); got != -1 {
		t.Fatalf("expected offline subgroup delay -1 when only measured member failed, got %d", got)
	}
	s.recordDelay("p1", "节点B", 62)
	s.publish()
	if got := findAuto(s.View().Groups); got != 62 {
		t.Fatalf("expected offline subgroup delay 62 from healthy member, got %d", got)
	}

	// 2. Online batch test run directly on 自动测速 must also update 自动测速 card in 主组.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "节点A") {
			http.Error(w, "timeout", 504)
			return
		}
		fmt.Fprint(w, `{"delay":48}`)
	}))
	defer srv.Close()
	s.core = &core{addr: srv.URL, http: srv.Client(), secret: "s", done: make(chan struct{})}
	s.state.Start = time.Now()
	s.state.Groups = acc.offline("rule")
	if _, err := s.batch(t.Context(), "自动测速"); err != nil {
		t.Fatal(err)
	}
	if got := findAuto(s.state.Groups); got != 48 {
		t.Fatalf("expected online subgroup batch to propagate 48 ms to parent group, got %d", got)
	}
}
