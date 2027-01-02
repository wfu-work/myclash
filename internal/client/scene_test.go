package client

import (
	"bytes"
	"myclash/internal/insight"
	"myclash/internal/network"
	"os"
	"path/filepath"
	"testing"
)

func TestSceneSwitchOnCore(t *testing.T) {
	path := os.Getenv("MYCLASH_TEST_CORE")
	if path == "" {
		t.Skip("set MYCLASH_TEST_CORE")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "work.yaml")
	body, _ := failoverFixture(t)
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(body)
	s := Service{ctx: t.Context(), path: path, disk: store{dir: dir, key: testKey}, proxy: network.New(dir), db: database{Settings: Settings{Scope: "local", Mode: "rule"}}}
	defer s.disconnect()
	run := func(a Action) {
		t.Helper()
		if _, err := s.act(t.Context(), a); err != nil {
			t.Fatalf("%s: %v", a.Op, err)
		}
		s.publish()
	}
	scene := func(op, id string) Action {
		return Action{Op: "scene", Value: s.db.Active, Scene: &insight.SceneEdit{Op: op, ID: id, Name: "工作", ProfileID: s.db.Active, Focus: "Main"}}
	}
	run(Action{Op: "file", Value: file})
	run(Action{Op: "choose", Value: "Main", Text: "A"})
	run(scene("create", ""))
	id := s.View().Scenes[0].ID
	run(Action{Op: "refresh", Value: s.db.Active})
	disk, err := s.disk.load()
	if err != nil || len(disk.Accounts[0].Scenes) != 1 || disk.Accounts[0].Scenes[0].ID != id {
		t.Fatal("lost saved scene", err)
	}
	run(Action{Op: "choose", Value: "Main", Text: "B"})
	run(Action{Op: "mode", Value: "direct"})
	run(scene("apply", id))
	if s.core != nil || s.db.Mode != "rule" || s.db.Accounts[0].Choices["Main"] != "A" || !s.View().Scenes[0].Matches {
		t.Fatal("offline apply", s.View().Scenes)
	}
	prev := s.View().Scenes[1]
	if !prev.Previous || prev.Node != "B" {
		t.Fatal(prev)
	}
	run(scene("apply", prev.ID))
	if s.core != nil || s.db.Mode != "direct" || s.db.Accounts[0].Choices["Main"] != "B" || len(s.View().Scenes) != 1 {
		t.Fatal("restore", s.View().Scenes)
	}
	run(Action{Op: "connect"})
	apply := scene("apply", id)
	before := s.core
	if _, err := s.act(t.Context(), apply); err == nil || s.core != before {
		t.Fatal("restarted without confirmation")
	}
	apply.Reconnect = true
	run(apply)
	if !s.View().Online() || s.db.Mode != "rule" || s.core == before || s.View().Groups[0].Now != "A" {
		t.Fatal("reconnect", s.View().Groups)
	}
	run(Action{Op: "stop"})
	write(bytes.ReplaceAll(body, []byte("A,"), []byte("C,")))
	run(Action{Op: "refresh", Value: s.db.Active})
	run(Action{Op: "choose", Value: "Main", Text: "B"})
	run(Action{Op: "connect"})
	before = s.core
	apply = scene("apply", id)
	apply.Reconnect = true
	if _, err := s.act(t.Context(), apply); err == nil || s.core != before || s.db.Accounts[0].Choices["Main"] != "B" {
		t.Fatal("stale node replaced current connection")
	}
	run(scene("update", id))
	if s.View().Scenes[0].Node != "B" {
		t.Fatal("could not repair scene")
	}
}
