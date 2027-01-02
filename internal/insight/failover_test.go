package insight

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestFailoverPolicy(t *testing.T) {
	p := Failover{Enabled: true, Group: "Main", Nodes: []string{"A", "B", "C"}, Interval: 30, Failures: 2, Cooldown: 60, Restore: true}
	if err := p.Validate(p.Nodes); err != nil {
		t.Fatal(err)
	}
	for _, nodes := range [][]string{{"A"}, {"A", "A"}, {"A", "missing"}, {"A", "DIRECT"}, {"B", "REJECT"}} {
		invalid := p
		invalid.Nodes = nodes
		if invalid.Validate(p.Nodes) == nil {
			t.Fatal(nodes)
		}
	}
	for _, typ := range []string{"Direct", "Reject", "GROUP", "Selector", "Fallback", "URLTest", "LoadBalance"} {
		if Candidate("n", typ) {
			t.Fatal(typ)
		}
	}
	if len(p.Pool([]string{"A", "new", "C"})) != 2 || p.PauseReason("direct", "A", p.Nodes) == "" || p.PauseReason("rule", "D", p.Nodes) == "" {
		t.Fatal("unsafe pool")
	}
	var checks atomic.Int32
	delays := map[string]int{"B": 80, "C": 30}
	probe := func(_ context.Context, n string) int { checks.Add(1); return delays[n] }
	now := time.Unix(1800000000, 0)
	w, next := (Watch{}).Check(t.Context(), p, "A", p.Nodes, now, probe)
	if w.Failed != 1 || next != "" || checks.Load() != 1 || w.Due(now) {
		t.Fatal(w, next)
	}
	delays["A"] = 20
	w, next = w.Check(t.Context(), p, "A", p.Nodes, now, probe)
	if w.Failed != 0 || next != "" {
		t.Fatal("success must reset consecutive failures")
	}
	delete(delays, "A")
	w, _ = w.Check(t.Context(), p, "A", p.Nodes, now, probe)
	w, next = w.Check(t.Context(), p, "A", p.Nodes, now, probe)
	if next != "C" || w.Primary != "A" {
		t.Fatal(w, next)
	}
	w = w.Switched(p, next, now)
	checks.Store(0)
	w, next = w.Check(t.Context(), p, "C", p.Nodes, now.Add(30*time.Second), probe)
	if checks.Load() != 1 || next != "" {
		t.Fatal("cooldown ignored")
	}
	delays["A"] = 200
	w, next = w.Check(t.Context(), p, "C", p.Nodes, now.Add(time.Minute), probe)
	if w.Recovered != 1 || next != "" {
		t.Fatal("premature failback", w)
	}
	w, next = w.Check(t.Context(), p, "C", p.Nodes, now.Add(90*time.Second), probe)
	if next != "A" {
		t.Fatal("no failback", w)
	}
	w, next = w.Check(t.Context(), p, "B", p.Nodes, now, probe)
	if w.Primary != "B" || next != "" || w.Failed != 0 {
		t.Fatal("manual choice ignored", w)
	}
	clear(delays)
	w, _ = w.Check(t.Context(), p, "B", p.Nodes, now, probe)
	w, next = w.Check(t.Context(), p, "B", p.Nodes, now, probe)
	if next != "" || w.Failed != 2 {
		t.Fatal("all failed", w)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	delays["C"] = 1
	_, next = w.Check(ctx, p, "B", p.Nodes, now, probe)
	if next != "" {
		t.Fatal("cancelled proposal")
	}
}
