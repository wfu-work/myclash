package client

import (
	"context"
	"errors"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"time"

	"myclash/internal/insight"
	"myclash/internal/network"
)

func (s *Service) measured(name string, ms int) {
	// A snapshot can remain visible while the next batch result arrives.
	s.readings = maps.Clone(s.readings)
	if s.readings == nil {
		s.readings = map[string][]insight.Reading{}
	}
	s.readings[name] = insight.Add(s.readings[name], ms, s.round)
	s.recordDelay(s.db.Active, name, ms)
}

func (s Snapshot) Available(n Node) bool {
	h := s.Readings[n.Name]
	return len(h) > 0 && h[0].Round == s.Round && h[0].MS > 0 && !builtinNode(n.Name) && !isSubGroupNode(s.Groups, n)
}

func (s Snapshot) Best(g Group) Node {
	var best Node
	if g.Kind != "Selector" {
		return best
	}
	for _, n := range g.Nodes {
		if s.Available(n) && (best.Name == "" || s.Readings[n.Name][0].MS < best.Delay) {
			best = n
			best.Delay = s.Readings[n.Name][0].MS
		}
	}
	return best
}

func (s *Service) insights(v *Snapshot) {
	if s.readingProfile != v.Active || s.target != s.db.DelayURL {
		s.readingProfile = v.Active
		s.target = s.db.DelayURL
		s.readings = nil
		s.round = 0
	}
	v.Readings = s.readings
	v.Round = s.round
	offline := !v.Online() && s.delayProfile == v.Active && len(s.delays) > 0
	if len(s.readings) == 0 && s.db.DelayURL == "" && !offline {
		return
	}
	// Only copy the groups whose preview differs from the live core or catalog.
	changed := false
	for i, g := range v.Groups {
		var nodes []Node
		for j, n := range g.Nodes {
			ms := n.Delay
			if h := s.readings[n.Name]; len(h) > 0 {
				ms = h[0].MS
			} else if s.db.DelayURL != "" {
				ms = 0
			} else if offline {
				ms = s.delays[n.Name]
			}
			if ms == n.Delay {
				continue
			}
			if nodes == nil {
				nodes = slices.Clone(g.Nodes)
			}
			nodes[j].Delay = ms
		}
		if nodes != nil {
			if !changed {
				v.Groups = slices.Clone(v.Groups)
				changed = true
			}
			v.Groups[i].Nodes = nodes
		}
	}
	if changed {
		v.Groups = deriveSubGroupDelays(v.Groups)
	}
}

func (s *Service) updateOverrides(ctx context.Context, d database, a Action) (string, error) {
	idx := s.index(d.Active)
	if idx < 0 || d.Active != a.Value {
		return "", errors.New("订阅已改变，请重新打开设置")
	}
	acc := &d.Accounts[idx]
	old := acc.Overrides
	if a.Op == "undoOverrides" {
		if acc.Previous == nil {
			return "", errors.New("没有可撤销的修改")
		}
		acc.Overrides = *acc.Previous
		acc.Previous = nil
	} else {
		if a.Overrides == nil {
			return "", errors.New("未提供覆写配置")
		}
		acc.Overrides = *a.Overrides
		acc.Previous = &old
	}
	root := filepath.Join(s.disk.dir, "core")
	if e := os.MkdirAll(root, 0700); e != nil {
		return "", errors.New("无法打开内核缓存")
	}
	dir, e := os.MkdirTemp(root, "check-")
	if e != nil {
		return "", errors.New("无法创建校验目录")
	}
	defer os.RemoveAll(dir)
	if err := validate(ctx, s.path, dir, acc); err != nil {
		return "", err
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err := s.save(d); err != nil {
		return "", err
	}
	if s.core != nil {
		if err := s.disconnect(); err != nil {
			return "", err
		}
		s.publish()
		if _, err := s.connect(ctx); err != nil {
			return "", errors.New("已保存但重连失败，可在代理与路由中撤销或修改配置")
		}
	}
	return "已应用当前订阅的配置覆写", nil
}

func (s *Service) diagnose(ctx context.Context, custom string) (string, error) {
	if s.core == nil {
		return "", errors.New("请先连接")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		report insight.Report
		err    error
	}
	done := make(chan result, 1)
	port, tun := s.db.Port, s.db.Scope == "tun"
	go func() {
		r, e := insight.Diagnose(ctx, port, network.DirectDialer(tun), custom)
		done <- result{r, e}
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-tick.C:
			s.poll()
			if s.core == nil {
				return "", errors.New("内核已断开")
			}
		case r := <-done:
			if r.err != nil {
				return "", r.err
			}
			s.state.Report = r.report
			return "网络检测完成", nil
		}
	}
}

func (s *Service) connections(stats *Stats, now time.Time) {
	prev := map[string]Connection{}
	for _, c := range s.state.Connections {
		prev[c.ID] = c
	}
	for i, c := range stats.Connections {
		if before, ok := prev[c.ID]; ok && !before.Sampled.IsZero() {
			if dt := now.Sub(before.Sampled).Seconds(); dt > 0 {
				c.UpRate = max(0, int64(float64(c.Upload-before.Upload)/dt))
				c.DownRate = max(0, int64(float64(c.Download-before.Download)/dt))
			}
		}
		c.Sampled = now
		stats.Connections[i] = c
		delete(prev, c.ID)
	}
	if len(prev) > 0 {
		closed := make([]Connection, 0, 100)
		for _, c := range prev {
			c.Closed = now
			closed = append(closed, c)
			if len(closed) == 100 {
				break
			}
		}
		s.state.Recent = append(closed, s.state.Recent[:min(len(s.state.Recent), 100-len(closed))]...)
	}
}

func (c Connection) Domain() string {
	host := c.Host
	if h, _, e := net.SplitHostPort(host); e == nil {
		host = h
	}
	d, _ := insight.Domain(host)
	return d
}
