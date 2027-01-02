package client

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"myclash/internal/insight"
)

func builtinNode(name string) bool {
	switch name {
	case "DIRECT", "REJECT", "REJECT-DROP", "PASS", "COMPATIBLE":
		return true
	}
	return false
}

func isSubGroupNode(groups []Group, n Node) bool {
	if builtinNode(n.Name) || n.Name == "GLOBAL" {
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
	// A live automatic group can keep a slower node due to tolerance or
	// failover policy. Only estimate from members without a current choice.
	if g.Now != "" {
		for _, n := range g.Nodes {
			if n.Name == g.Now {
				return n.Delay
			}
		}
	}
	switch strings.ToLower(g.Kind) {
	case "selector", "select":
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

// Resolve each group once, children first. A zero is significant: a new
// unmeasured selection must clear the old exit's reading in every parent.
func deriveSubGroupDelays(groups []Group) []Group {
	out := slices.Clone(groups)
	indices := make(map[string]int, len(out))
	for i, g := range out {
		indices[g.Name] = i
	}
	resolved := make([]bool, len(out))
	delays := make([]int, len(out))
	var resolve func(int) int
	resolve = func(i int) int {
		if resolved[i] {
			return delays[i]
		}
		resolved[i] = true // A cycle encountered while visiting resolves to zero.
		g := &out[i]
		cloned := false
		for j, node := range g.Nodes {
			child, ok := indices[node.Name]
			if !ok {
				continue
			}
			if d := resolve(child); d != node.Delay {
				if !cloned {
					g.Nodes = slices.Clone(g.Nodes)
					cloned = true
				}
				g.Nodes[j].Delay = d
			}
		}
		delays[i] = groupEffectiveDelay(*g)
		return delays[i]
	}
	for i := range out {
		resolve(i)
	}
	return out
}

func (s *Service) batch(ctx context.Context, name string) (string, error) {
	return s.batchOn(ctx, s.core, s.state.Groups, name)
}

// The same node often appears in GLOBAL, a manual selector and several
// automatic groups. Use a single bounded queue for the entire group tree.
func batchTargets(groups []Group, name string) ([]Node, map[string]bool) {
	members := make(map[string][]Node, len(groups))
	for _, g := range groups {
		members[g.Name] = g.Nodes
	}
	var leaves []Node
	seen := map[string]bool{name: true}
	var visit func(string)
	visit = func(group string) {
		for _, n := range members[group] {
			if seen[n.Name] || builtinNode(n.Name) {
				continue
			}
			seen[n.Name] = true
			if _, ok := members[n.Name]; ok {
				visit(n.Name)
			} else {
				leaves = append(leaves, n)
			}
		}
	}
	visit(name)
	delete(seen, name)
	return leaves, seen
}

func (s *Service) batchOn(ctx context.Context, core *core, groups []Group, name string) (string, error) {
	if core == nil {
		return "", errors.New("请先连接")
	}
	leaves, testing := batchTargets(groups, name)
	if len(leaves) == 0 {
		return "", errors.New("此分组没有可测速的节点")
	}
	s.round++
	target := insight.Target(s.db.DelayURL)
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
	count, passed := 0, 0
	liveSession := s.core == core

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
				delay, _ := core.testAt(runCtx, n.Name, target)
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
			s.measured(m.name, m.ms)
			groups = deriveSubGroupDelays(applyNodeDelay(groups, m.name, m.ms))
			if liveSession {
				s.state.Groups = groups
			}
			s.state.Busy = fmt.Sprintf("正在测速 %d / %d", count, len(leaves))
			s.publish()
		}
	}

	if e := ctx.Err(); e != nil {
		return "", e
	}
	s.syncDelays(s.db.Active, groups)
	// The remaining entries are group cards. Refresh the core's actual
	// automatic choices without running a second round of network probes.
	if len(s.testing) > 0 {
		if refreshed, err := core.groups(ctx, s.db.Mode); err == nil {
			if liveSession {
				s.state.Groups = refreshed
			}
			s.syncDelays(s.db.Active, refreshed)
		}
	}
	return fmt.Sprintf("测速完成，%d / %d 个节点可用", passed, count), nil
}
