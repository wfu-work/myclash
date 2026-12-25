package client

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

func isSubGroupNode(groups []Group, n Node) bool {
	if n.Name == "DIRECT" || n.Name == "REJECT" || n.Name == "PASS" || n.Name == "COMPATIBLE" || n.Name == "GLOBAL" {
		return false
	}
	if slices.ContainsFunc(groups, func(g Group) bool { return g.Name == n.Name }) {
		return true
	}
	switch strings.ToLower(n.Kind) {
	case "urltest", "fallback", "loadbalance", "selector", "策略组":
		return true
	}
	return false
}

func applyNodeDelay(groups []Group, target string, delay int) []Group {
	out := slices.Clone(groups)
	for j, g := range out {
		if !slices.ContainsFunc(g.Nodes, func(n Node) bool { return n.Name == target }) {
			continue
		}
		g.Nodes = slices.Clone(g.Nodes)
		for k, n := range g.Nodes {
			if n.Name == target {
				g.Nodes[k].Delay = delay
			}
		}
		out[j] = g
	}
	return out
}

func groupEffectiveDelay(g Group) int {
	switch strings.ToLower(g.Kind) {
	case "selector", "select":
		for _, n := range g.Nodes {
			if n.Name == g.Now {
				return n.Delay
			}
		}
		return 0
	case "fallback":
		failed := false
		for _, n := range g.Nodes {
			if n.Delay > 0 {
				return n.Delay
			}
			if n.Delay < 0 {
				failed = true
			}
		}
		if failed {
			return -1
		}
		return 0
	default:
		best := 0
		failed := false
		for _, n := range g.Nodes {
			if n.Delay > 0 && (best == 0 || n.Delay < best) {
				best = n.Delay
			} else if n.Delay < 0 {
				failed = true
			}
		}
		if best > 0 {
			return best
		}
		if failed {
			return -1
		}
		return 0
	}
}

func deriveSubGroupDelays(groups []Group) []Group {
	out := slices.Clone(groups)
	for range 4 {
		changed := false
		derived := make(map[string]int, len(out))
		for _, g := range out {
			if g.Name == "GLOBAL" {
				continue
			}
			if d := groupEffectiveDelay(g); d != 0 {
				derived[g.Name] = d
			}
		}
		if len(derived) == 0 {
			break
		}
		for gi, g := range out {
			cloned := false
			for ni, n := range g.Nodes {
				if d, ok := derived[n.Name]; ok && n.Delay != d {
					if !cloned {
						g.Nodes = slices.Clone(g.Nodes)
						cloned = true
					}
					g.Nodes[ni].Delay = d
					changed = true
				}
			}
			if cloned {
				out[gi] = g
			}
		}
		if !changed {
			break
		}
	}
	return out
}

func (s *Service) batch(ctx context.Context, name string) (string, error) {
	return s.batchOn(ctx, s.core, s.state.Groups, name)
}

func (s *Service) batchOn(ctx context.Context, core *core, groups []Group, name string) (string, error) {
	if core == nil {
		return "", errors.New("请先连接")
	}
	var leaves []Node
	var subgroups []Node
	for _, g := range groups {
		if g.Name == name {
			for _, n := range g.Nodes {
				if n.Name == "REJECT" || n.Name == "REJECT-DROP" || n.Name == "DIRECT" || n.Name == "PASS" || n.Name == "COMPATIBLE" {
					continue
				}
				if isSubGroupNode(groups, n) {
					subgroups = append(subgroups, n)
				} else {
					leaves = append(leaves, n)
				}
			}
		}
	}
	if len(leaves)+len(subgroups) == 0 {
		return "", errors.New("此分组没有可测速的节点")
	}
	testing := make(map[string]bool, len(leaves)+len(subgroups))
	for _, n := range leaves {
		testing[n.Name] = true
	}
	for _, sg := range subgroups {
		testing[sg.Name] = true
	}
	s.testing = testing
	defer func() {
		s.testing = nil
		s.publish()
	}()
	s.publish()

	type measurement struct {
		name string
		ms   int
	}
	total := len(leaves)
	if total == 0 {
		total = len(subgroups)
	}
	count, passed := 0, 0
	liveSession := s.core == core

	if len(leaves) > 0 {
		results := make(chan measurement, len(leaves))
		jobs := make(chan Node, len(leaves))
		for _, n := range leaves {
			jobs <- n
		}
		close(jobs)
		runCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		var wg sync.WaitGroup
		for range min(6, len(leaves)) {
			wg.Go(func() {
				for n := range jobs {
					if runCtx.Err() != nil {
						return
					}
					delay, _ := core.test(runCtx, n.Name)
					results <- measurement{n.Name, delay}
				}
			})
		}
		go func() { wg.Wait(); close(results) }()
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
	loop:
		for {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-core.done:
				return "", errors.New("内核已退出")
			case <-s.relay:
				return "", errors.New("中继已退出")
			case <-tick.C:
				if liveSession {
					s.poll()
					if s.core == nil {
						return "", errors.New("内核无响应")
					}
				}
			case m, ok := <-results:
				if !ok {
					break loop
				}
				if e := ctx.Err(); e != nil {
					return "", e
				}
				count++
				if m.ms > 0 {
					passed++
				}
				delete(s.testing, m.name)
				s.recordDelay(s.db.Active, m.name, m.ms)
				groups = deriveSubGroupDelays(applyNodeDelay(groups, m.name, m.ms))
				if liveSession {
					s.state.Groups = groups
				}
				s.state.Busy = fmt.Sprintf("正在测速 %d / %d", count, len(leaves))
				s.publish()
			}
		}
	}

	for _, sg := range subgroups {
		if e := ctx.Err(); e != nil {
			return "", e
		}
		delay, _ := core.testGroup(ctx, sg.Name)
		if e := ctx.Err(); e != nil {
			return "", e
		}
		delete(s.testing, sg.Name)
		s.recordDelay(s.db.Active, sg.Name, delay)
		groups = deriveSubGroupDelays(applyNodeDelay(groups, sg.Name, delay))
		if liveSession {
			s.state.Groups = groups
		}
		if len(leaves) == 0 {
			count++
			if delay > 0 {
				passed++
			}
			s.state.Busy = fmt.Sprintf("正在测速 %d / %d", count, total)
		}
		s.publish()
	}

	if e := ctx.Err(); e != nil {
		return "", e
	}
	s.syncDelays(s.db.Active, groups)
	if len(subgroups) > 0 {
		if refreshed, err := core.groups(ctx, s.db.Mode); err == nil {
			if liveSession {
				s.state.Groups = refreshed
			}
			s.syncDelays(s.db.Active, refreshed)
		}
	}
	return fmt.Sprintf("测速完成，%d / %d 个节点可用", passed, count), nil
}
