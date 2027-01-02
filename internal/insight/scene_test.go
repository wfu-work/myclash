package insight

import (
	"strings"
	"testing"
)

func TestSceneSnapshotAndEdit(t *testing.T) {
	env := Environment{Mode: "rule", Scope: "vpn", Packages: []string{"z", "a"}}
	choices := map[string]string{"Main": "A"}
	o := Overrides{Rules: []Rule{{Domain: "example.org", Target: "Main"}, {Disabled: true}}, DNS: "1.1.1.1"}
	f := Failover{Enabled: true, Group: "Main", Nodes: []string{"A", "B"}, Interval: 30, Failures: 2, Cooldown: 60}
	current := Capture(env, "Main", choices, o, f)
	env.Packages[0] = "other"
	choices["Main"] = "B"
	o.Rules[0].Target = "DIRECT"
	f.Nodes[0] = "C"
	if current.Environment.Packages[1] != "z" || current.Choices["Main"] != "A" || current.Overrides.Rules[0].Target != "Main" || current.Failover.Nodes[0] != "A" {
		t.Fatal("mutable scene")
	}
	saved, err := EditScenes(nil, SceneEdit{Op: "create", Name: " Work "}, current, "s")
	if err != nil || saved[0].Name != "Work" {
		t.Fatal(saved, err)
	}
	for _, bad := range []string{"work", " ", strings.Repeat("工", 33), "x\ny"} {
		if _, err := EditScenes(saved, SceneEdit{Op: "create", Name: bad}, current, "b"); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	summary := saved[0].Summary("p", &current, false)
	if !summary.Matches || summary.Rules != 1 || !summary.Automatic || summary.Node != "A" {
		t.Fatal(summary)
	}
	next := Capture(env, "Main", choices, o, f)
	renamed, err := EditScenes(saved, SceneEdit{Op: "rename", ID: "s", Name: "新名称"}, next, "")
	if err != nil || renamed[0].Choices["Main"] != "A" || saved[0].Name != "Work" || renamed[0].Summary("p", &next, false).Matches {
		t.Fatal(renamed, err)
	}
	updated, err := EditScenes(renamed, SceneEdit{Op: "update", ID: "s", Name: "新名称"}, next, "")
	if err != nil || updated[0].ID != "s" || updated[0].Choices["Main"] != "B" {
		t.Fatal(updated, err)
	}
	removed, err := EditScenes(updated, SceneEdit{Op: "delete", ID: "s"}, Scene{}, "")
	if err != nil || len(removed) != 0 || updated[0].ID != "s" {
		t.Fatal(removed, err)
	}
	if _, err := FindScene(removed, "s"); err == nil {
		t.Fatal("unknown id")
	}
}

func TestSceneChecksMembershipBeforeSwitch(t *testing.T) {
	f := Failover{Enabled: true, Group: "Main", Nodes: []string{"A", "B"}, Interval: 30, Failures: 2, Cooldown: 60}
	s := Capture(Environment{Mode: "global"}, "Main", map[string]string{"GLOBAL": "Main", "Main": "A"}, Overrides{}, f)
	groups := map[string][]string{"GLOBAL": {"Main"}, "Main": {"A", "B"}}
	if s.Focus != "GLOBAL" || s.Validate(groups, groups["Main"]) != nil {
		t.Fatal(s)
	}
	if s.Validate(groups, []string{"A"}) == nil {
		t.Fatal("missing backup")
	}
	delete(groups, "GLOBAL")
	if s.Validate(groups, groups["Main"]) == nil {
		t.Fatal("missing selector")
	}
	groups["GLOBAL"] = []string{"Main"}
	groups["Main"] = []string{"B"}
	if s.Validate(groups, f.Nodes) == nil {
		t.Fatal("missing node")
	}
}
