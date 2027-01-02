package client

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"myclash/internal/insight"
	"myclash/internal/network"
)

func TestRecentMeasurementIsolation(t *testing.T) {
	g := Group{Name: "Test", Kind: "Selector", Nodes: []Node{{Name: "DIRECT"}, {Name: "bad"}, {Name: "old"}, {Name: "auto"}, {Name: "first"}, {Name: "other"}}}
	s := Snapshot{Groups: []Group{g, {Name: "auto", Kind: "URLTest"}}, Round: 2, Readings: map[string][]insight.Reading{}}
	for i, n := range g.Nodes {
		s.Readings[n.Name] = insight.Add(nil, []int{1, -1, 2, 3, 80, 130}[i], []int64{2, 2, 1, 2, 2, 2}[i])
	}
	if best := s.Best(g); best.Name != "first" {
		t.Fatal(best)
	}
	g.Kind = "URLTest"
	if best := s.Best(g); best.Name != "" {
		t.Fatal(best)
	}
}

func TestConnectionHistoryRates(t *testing.T) {
	var s Service
	now := time.Now()
	s.state.Connections = []Connection{{ID: "old", Host: "example.org:443"}, {ID: "new", Sampled: now, Upload: 10}}
	stats := Stats{Connections: []Connection{{ID: "new", Upload: 50}}}
	s.connections(&stats, now.Add(2*time.Second))
	if len(s.state.Recent) != 1 || s.state.Recent[0].Domain() != "example.org" || stats.Connections[0].UpRate != 20 {
		t.Fatal(s.state.Recent, stats)
	}
}

func TestOverrideRefreshUndo(t *testing.T) {
	path := os.Getenv("MYCLASH_TEST_CORE")
	if path == "" {
		t.Skip("set MYCLASH_TEST_CORE")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "profile.yaml")
	data := []byte("proxies: [{name: loop, type: http, server: 127.0.0.1, port: 19888}]\nproxy-groups: [{name: Route, type: select, proxies: [loop]}]")
	if err := os.WriteFile(src, data, 0600); err != nil {
		t.Fatal(err)
	}
	s := Service{path: path, disk: store{dir: dir, key: testKey}, proxy: network.New(dir), db: database{Settings: Settings{Scope: "local", Mode: "rule", Port: 7890}}}
	apply := func(a Action) {
		t.Helper()
		if _, e := s.act(t.Context(), a); e != nil {
			t.Fatal(e)
		}
	}
	apply(Action{Op: "file", Value: src})
	id := s.db.Active
	o := insight.Overrides{Rules: []insight.Rule{{Domain: "example.org", Target: "Route"}}, Final: "REJECT"}
	apply(Action{Op: "overrides", Value: id, Overrides: &o})
	if _, err := s.act(t.Context(), Action{Op: "overrides", Value: id, Overrides: &insight.Overrides{Final: "removed"}}); err == nil {
		t.Fatal("accepted unknown group")
	}
	apply(Action{Op: "refresh", Value: id})
	saved, err := s.disk.load()
	if err != nil || saved.Active == id || saved.Accounts[0].Overrides.Final != "REJECT" || string(saved.Accounts[0].Data) != string(data) {
		t.Fatal("refresh lost local override", err)
	}
	apply(Action{Op: "undoOverrides", Value: s.db.Active})
	if s.db.Accounts[0].Overrides.Final != "" || s.db.Accounts[0].Previous != nil {
		t.Fatal("undo failed")
	}
}
