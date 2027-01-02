package client

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"myclash/internal/insight"
	"myclash/internal/network"
)

func failoverFixture(t *testing.T) ([]byte, *atomic.Bool) {
	t.Helper()
	var healthy atomic.Bool
	node := func(primary bool) int {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if primary && !healthy.Load() {
				w.WriteHeader(502)
				return
			}
			if r.Method == "CONNECT" && r.Host == "probe.invalid:80" {
				conn, rw, e := w.(http.Hijacker).Hijack()
				if e != nil {
					return
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(4 * time.Second))
				io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
				for range 2 {
					req, e := http.ReadRequest(rw.Reader)
					if e != nil || req.Method != "HEAD" || req.URL.Path != "/check" {
						return
					}
					io.WriteString(conn, "HTTP/1.1 204 No Content\r\n\r\n")
				}
				return
			}
			w.WriteHeader(400)
		}))
		t.Cleanup(server.Close)
		return server.Listener.Addr().(*net.TCPAddr).Port
	}
	return []byte(fmt.Sprintf("proxies:\n  - {name: A, type: http, server: 127.0.0.1, port: %d}\n  - {name: B, type: http, server: 127.0.0.1, port: %d}\nproxy-groups:\n  - {name: Main, type: select, proxies: [A, B, DIRECT]}\nrules: [\"MATCH,Main\"]\n", node(true), node(false))), &healthy
}

func TestFailoverOnCore(t *testing.T) {
	path := os.Getenv("MYCLASH_TEST_CORE")
	if path == "" {
		t.Skip("set MYCLASH_TEST_CORE")
	}
	body, healthy := failoverFixture(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "pool.yaml")
	if err := os.WriteFile(file, body, 0600); err != nil {
		t.Fatal(err)
	}
	s := Service{ctx: t.Context(), path: path, disk: store{dir: dir, key: testKey}, proxy: network.New(dir), db: database{Settings: Settings{Scope: "local", Mode: "rule", DelayURL: "http://probe.invalid/check"}}}
	defer s.disconnect()
	run := func(a Action) {
		t.Helper()
		if _, e := s.act(t.Context(), a); e != nil {
			t.Fatal(e)
		}
		s.publish()
	}
	run(Action{Op: "file", Value: file})
	run(Action{Op: "choose", Value: "Main", Text: "A"})
	f := insight.Failover{Enabled: true, Group: "Main", Nodes: []string{"A", "B"}, Interval: 30, Cooldown: 60, Failures: 2, Restore: true}
	run(Action{Op: "failover", Value: s.db.Active, Failover: &f})
	run(Action{Op: "refresh", Value: s.db.Active})
	if !s.View().Failover.Enabled {
		t.Fatal("lost pool on refresh")
	}
	run(Action{Op: "connect"})
	check := func(want string) {
		t.Helper()
		if err := s.startCheck(time.Now(), true); err != nil {
			t.Fatal(err)
		}
		select {
		case result := <-s.health:
			s.finishCheck(result)
		case <-time.After(8 * time.Second):
			t.Fatal("stalled check")
		}
		groups, e := s.core.groups(t.Context(), "rule")
		if now, _ := PoolMembers(groups, "Main"); e != nil || now != want || len(s.View().Readings) != 0 || s.db.Accounts[0].Choices["Main"] != "A" {
			t.Fatalf("expected %s, got %s, %+v %v", want, now, s.state.Watch, e)
		}
	}
	check("A")
	check("B")
	if s.state.Watch.Event == "" {
		t.Fatal("missing switch event")
	}
	healthy.Store(true)
	s.state.Watch.SwitchedAt = time.Now().Add(-2 * time.Minute).UnixMilli()
	check("B")
	check("A")
	if err := s.startCheck(time.Now(), true); err != nil {
		t.Fatal(err)
	}
	run(Action{Op: "choose", Value: "Main", Text: "DIRECT"})
	if s.health != nil || s.state.Watch.Checking || s.startCheck(time.Now(), true) == nil {
		t.Fatal("manual selection must cancel and pause the watch")
	}
}
