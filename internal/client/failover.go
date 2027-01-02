package client

import (
	"context"
	"errors"
	"slices"
	"time"

	"myclash/internal/insight"
)

// PoolMembers excludes automatic groups and aliases of built-in exits.
func PoolMembers(groups []Group, name string) (string, []string) {
	for _, g := range groups {
		if g.Name != name || g.Kind != "Selector" {
			continue
		}
		var nodes []string
		for _, n := range g.Nodes {
			if insight.Candidate(n.Name, n.Kind) && !isSubGroupNode(groups, n) {
				nodes = append(nodes, n.Name)
			}
		}
		return g.Now, nodes
	}
	return "", nil
}

type checkResult struct {
	state          insight.Watch
	previous, next string
}

func (s *Service) cancelCheck(reset bool) {
	if s.cancelHealth != nil {
		s.cancelHealth()
		s.cancelHealth = nil
	}
	s.health = nil
	s.state.Watch.Checking = false
	if reset {
		s.state.Watch = insight.Watch{}
	}
}

func (s *Service) configureFailover(d database, a Action) (string, error) {
	i := s.index(a.Value)
	if i < 0 || d.Active != a.Value || a.Failover == nil {
		return "", errors.New("请重新打开当前订阅的自动切换设置")
	}
	f := *a.Failover
	groups := s.state.Groups
	if s.core == nil {
		groups = d.Accounts[i].offline(d.Mode)
	}
	_, members := PoolMembers(groups, f.Group)
	if err := f.Validate(members); err != nil {
		return "", err
	}
	f.Nodes = slices.Clone(f.Nodes)
	d.Accounts[i].Failover = f
	if err := s.save(d); err != nil {
		return "", err
	}
	s.cancelCheck(true)
	if !f.Enabled {
		return "已关闭故障自动切换", nil
	}
	return "已保存备用节点池", nil
}

func (s *Service) startCheck(now time.Time, manual bool) error {
	i := s.index(s.db.Active)
	if s.core == nil || i < 0 {
		return errors.New("请先连接")
	}
	f := s.db.Accounts[i].Failover
	w := s.state.Watch
	if !f.Enabled {
		if !manual {
			return nil
		}
		return errors.New("未开启故障自动切换")
	}
	if w.Checking || (!manual && !w.Due(now)) {
		return nil
	}
	current, nodes := PoolMembers(s.state.Groups, f.Group)
	pool := f.Pool(nodes)
	reason := f.PauseReason(s.db.Mode, current, pool)
	if s.db.Mode == "global" && f.Group != "GLOBAL" {
		if selected, _ := PoolMembers(s.state.Groups, "GLOBAL"); selected != f.Group {
			reason = "全局出口未使用此策略组，已暂停"
		}
	}
	if reason != "" {
		s.state.Watch = w.Wait(f, reason, now)
		s.publish()
		if manual {
			return errors.New(reason)
		}
		return nil
	}
	ctx, cancel := context.WithCancel(s.ctx)
	results := make(chan checkResult, 1)
	s.health = results
	s.cancelHealth = cancel
	s.state.Watch.Checking = true
	c, target := s.core, insight.Target(s.db.DelayURL)
	s.publish()
	go func() {
		defer cancel()
		status, next := w.Check(ctx, f, current, pool, now, func(ctx context.Context, name string) int {
			ms, _ := c.testAt(ctx, name, target)
			return ms
		})
		results <- checkResult{status, current, next}
	}()
	return nil
}

// Only the owner goroutine switches the selector. A manual change, disconnect
// or cancellation detaches the old result channel before it can be consumed.
func (s *Service) finishCheck(r checkResult) {
	s.cancelCheck(false)
	i := s.index(s.db.Active)
	if i < 0 || s.core == nil {
		return
	}
	f := s.db.Accounts[i].Failover
	w := r.state
	if r.next != "" {
		ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
		defer cancel()
		groups, err := s.core.groups(ctx, s.db.Mode)
		current, members := PoolMembers(groups, f.Group)
		if err != nil || current != r.previous || !slices.Contains(f.Pool(members), r.next) {
			w = w.Wait(f, "节点池或当前选择已变更，跳过切换", time.Now())
		} else if err = s.core.choose(ctx, f.Group, r.next); err != nil {
			w.Detail = "切换失败，下次检测时重试"
			s.record(w.Detail)
		} else {
			for i, g := range groups {
				if g.Name == f.Group {
					groups[i].Now = r.next
				}
			}
			s.state.Groups = deriveSubGroupDelays(groups)
			w = w.Switched(f, r.next, time.Now())
			s.state.Notice = "自动切换 · " + w.Event
			s.state.Revision++
			s.record(s.state.Notice)
		}
	}
	s.state.Watch = w
	s.publish()
}
