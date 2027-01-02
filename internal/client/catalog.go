package client

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Only project names and protocols. Never expose raw provider URLs, credentials
// or YAML to the view. Resolve dynamic providers exclusively through Mihomo.
func (a *account) indexNodes() {
	type entry struct{ Name, Type string }
	var conf struct {
		Proxies []entry
		Groups  []struct {
			Name, Type string
			Proxies    []string
			All        bool `yaml:"include-all"`
			AllProxies bool `yaml:"include-all-proxies"`
			Filter     string
			Exclude    string `yaml:"exclude-filter"`
		} `yaml:"proxy-groups"`
	}
	a.catalog = []Group{}
	if yaml.Unmarshal(a.Data, &conf) != nil {
		return
	}
	var all []string
	kind := map[string]string{"DIRECT": "Direct", "REJECT": "Reject", "PASS": "Pass"}
	for _, n := range conf.Proxies {
		if n.Name == "" {
			continue
		}
		all = append(all, n.Name)
		kind[n.Name] = strings.ToUpper(n.Type)
	}
	for _, g := range conf.Groups {
		kind[g.Name] = "策略组"
	}
	// An include-all profile may fan out the same nodes across many groups.
	// Bound only the offline preview. Live membership always comes from the core.
	budget := 150000
	add := func(name, typ string, names []string) {
		if name == "" || len(names) == 0 || len(names) > budget {
			return
		}
		group := Group{Name: name, Kind: typ}
		seen := make(map[string]bool)
		for _, n := range names {
			if n == "" || seen[n] {
				continue
			}
			seen[n] = true
			group.Nodes = append(group.Nodes, Node{Name: n, Kind: kind[n]})
			if typ == "Selector" && group.Now == "" {
				group.Now = n
			}
		}
		if len(group.Nodes) > 0 {
			budget -= len(group.Nodes)
			a.catalog = append(a.catalog, group)
		}
	}
	if len(conf.Groups) == 0 {
		kind["myclash"] = "策略组"
		add("myclash", "Selector", all)
	}
	for _, g := range conf.Groups {
		typ := g.Type
		if strings.EqualFold(typ, "select") {
			typ = "Selector"
		}
		names := g.Proxies
		if (g.All || g.AllProxies) && g.Filter == "" && g.Exclude == "" {
			if len(names)+len(all) > budget {
				continue
			}
			names = append(slices.Clone(names), all...)
		}
		add(g.Name, typ, names)
	}
	// Mihomo's GLOBAL selector also accepts other groups as exits. Keep
	// saved group selections visible when the core is stopped.
	if len(all) > 0 && kind["GLOBAL"] == "" {
		names := slices.Clone(all)
		for _, group := range a.catalog {
			names = append(names, group.Name)
		}
		add("GLOBAL", "Selector", append(names, "DIRECT", "REJECT"))
	}
}

// Offline lists are a preview of the saved selection. Live measurements and
// automatic policy decisions are never replayed as if they were current.
func (a account) offline(mode string) []Group {
	groups := slices.Clone(a.catalog)
	primary := a.Primary
	if mode == "global" {
		primary = "GLOBAL"
	}
	for i, g := range groups {
		if chosen := a.Choices[g.Name]; chosen != "" && containsNode(g, chosen) {
			groups[i].Now = chosen
		}
	}
	if i := slices.IndexFunc(groups, func(g Group) bool { return g.Name == primary }); i > 0 {
		groups[0], groups[i] = groups[i], groups[0]
	}
	return groups
}

func containsNode(g Group, name string) bool {
	return slices.ContainsFunc(g.Nodes, func(n Node) bool { return n.Name == name })
}

// Both live and temporary cores must use the same saved selector choices.
func (c *core) applySelections(ctx context.Context, acc account, mode string) ([]Group, error) {
	groups, e := c.groups(ctx, mode)
	if e != nil {
		return nil, e
	}
	changed := false
	for _, g := range groups {
		name := acc.Choices[g.Name]
		if name != "" && !containsNode(g, name) {
			name = ""
		}
		if name == "" && g.Name == "GLOBAL" && g.Now == "DIRECT" {
			for _, n := range g.Nodes {
				if !builtinNode(n.Name) {
					name = n.Name
					break
				}
			}
		}
		if name != "" && name != g.Now && g.Kind == "Selector" {
			changed = true
			if e = c.choose(ctx, g.Name, name); e != nil {
				return nil, e
			}
		}
	}
	if changed {
		return c.groups(ctx, mode)
	}
	return groups, nil
}

func (s *Service) nodeAction(ctx context.Context, a Action, d database) (string, error) {
	idx := s.index(d.Active)
	if idx < 0 {
		return "", errors.New("请先导入订阅")
	}
	acc := &d.Accounts[idx]
	groups := s.state.Groups
	if s.core == nil {
		groups = acc.offline(d.Mode)
	}
	pos := slices.IndexFunc(groups, func(g Group) bool { return g.Name == a.Value && containsNode(g, a.Text) })
	if pos < 0 {
		return "", errors.New("该节点已不在当前策略组中，请重新选择")
	}
	if a.Op == "favorite" {
		fav := slices.Clone(acc.Favorites)
		if i := slices.Index(fav, a.Text); i >= 0 {
			fav = slices.Delete(fav, i, i+1)
		} else {
			fav = append([]string{a.Text}, fav...)
		}
		acc.Favorites = fav
		return "", s.save(d)
	}
	g := groups[pos]
	if g.Kind != "Selector" {
		return "", errors.New("该策略组由内核自动选择")
	}
	if g.Name == acc.Failover.Group || g.Name == "GLOBAL" {
		s.cancelCheck(true)
	}
	acc.Choices = maps.Clone(acc.Choices)
	if acc.Choices == nil {
		acc.Choices = map[string]string{}
	}
	acc.Choices[g.Name] = a.Text
	if d.Mode == "direct" {
		d.Mode = "rule"
	}
	if s.core != nil {
		if err := s.core.choose(ctx, g.Name, a.Text); err != nil {
			return "", err
		}
		if d.Mode != s.db.Mode {
			if err := s.core.mode(ctx, d.Mode); err != nil {
				_ = s.core.choose(ctx, g.Name, g.Now)
				return "", err
			}
		}
	}
	if err := s.save(d); err != nil {
		if s.core != nil {
			_ = s.core.choose(ctx, g.Name, g.Now)
			_ = s.core.mode(ctx, s.db.Mode)
		}
		return "", err
	}
	if s.core != nil {
		live, e := s.core.groups(ctx, d.Mode)
		if e != nil {
			return "", e
		}
		s.state.Groups = live
	}
	return "已选择 " + a.Text, nil
}

func (s *Service) refreshAll(ctx context.Context) (string, error) {
	total := len(s.db.Accounts)
	if total == 0 {
		return "", errors.New("请先导入订阅")
	}
	failed := 0
	for i := range total {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		s.state.Busy = fmt.Sprintf("正在更新订阅 %d / %d", i+1, total)
		s.publish()
		p := s.db.Accounts[i]
		if _, err := s.act(ctx, Action{Op: "refresh", Value: p.ID}); err != nil {
			failed++
			s.record(p.Name + " 更新失败，" + err.Error())
		}
	}
	if failed > 0 {
		return "", fmt.Errorf("%d 份订阅更新失败，已保留原配置，详情见运行日志", failed)
	}
	return fmt.Sprintf("已更新 %d 份订阅", total), nil
}
