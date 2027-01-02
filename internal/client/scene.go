package client

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"time"

	"myclash/internal/insight"
	"myclash/internal/network"
)

func manualGroups(groups []Group) map[string][]string {
	out := map[string][]string{}
	for _, g := range groups {
		if g.Kind != "Selector" {
			continue
		}
		for _, node := range g.Nodes {
			out[g.Name] = append(out[g.Name], node.Name)
		}
	}
	return out
}

func (s *Service) captureScene(a account, focus string) insight.Scene {
	groups := s.state.Groups
	if s.core == nil {
		groups = a.offline(s.db.Mode)
	}
	choices := map[string]string{}
	first := ""
	for _, g := range groups {
		if g.Kind != "Selector" || g.Now == "" {
			continue
		}
		saved := a.Choices[g.Name]
		if g.Name == "GLOBAL" && s.db.Mode != "global" {
			if saved != "" && containsNode(g, saved) {
				choices[g.Name] = saved
			}
			continue
		}
		if first == "" {
			first = g.Name
		}
		// A temporary automatic failover must never replace the manual preference.
		selected := g.Now
		if a.Failover.Group == g.Name && s.state.Watch.Primary != "" && containsNode(g, s.state.Watch.Primary) {
			selected = s.state.Watch.Primary
		}
		if saved != "" && containsNode(g, saved) {
			selected = saved
		}
		choices[g.Name] = selected
	}
	if choices[focus] == "" {
		focus = first
	}
	return insight.Capture(insight.Environment{Mode: s.db.Mode, Scope: s.db.Scope}, focus, choices, a.Overrides, a.Failover)
}

func (s *Service) sceneList(v *Snapshot) {
	for _, a := range s.db.Accounts {
		var current *insight.Scene
		if v.Active == a.ID && len(a.Scenes) > 0 {
			c := s.captureScene(a, "")
			current = &c
		}
		for _, saved := range a.Scenes {
			entry := saved.Summary(a.ID, current, false)
			entry.Matches = entry.Matches && saved.Environment.Mode == v.Mode && saved.Environment.Scope == v.Scope
			v.Scenes = append(v.Scenes, entry)
		}
		if prev := s.returnScene; prev != nil && prev.ProfileID == a.ID {
			v.Scenes = append(v.Scenes, prev.Scene.Summary(a.ID, nil, true))
		}
	}
}

func (s *Service) sceneAction(ctx context.Context, d database, action Action) (string, error) {
	if action.Scene == nil || action.Value != s.db.Active {
		return "", errors.New("当前订阅已变更，请重新打开场景")
	}
	req := *action.Scene
	i := s.index(req.ProfileID)
	from := s.index(d.Active)
	if i < 0 || from < 0 {
		return "", errors.New("未找到场景对应的订阅")
	}
	a := &d.Accounts[i]
	if req.Op != "apply" {
		var current insight.Scene
		if req.Op == "create" || req.Op == "update" {
			if i != from {
				return "", errors.New("请先切换到场景所属订阅")
			}
			current = s.captureScene(*a, req.Focus)
		}
		scenes, err := insight.EditScenes(a.Scenes, req, current, token(12))
		if err != nil {
			return "", err
		}
		a.Scenes = scenes
		if err = s.save(d); err != nil {
			return "", err
		}
		if req.Op == "delete" {
			return "已删除场景", nil
		}
		return "已保存场景 · " + req.Name, nil
	}
	scene, err := insight.FindScene(a.Scenes, req.ID)
	undo := s.returnScene != nil && s.returnScene.ProfileID == a.ID && s.returnScene.Scene.ID == req.ID
	if undo {
		scene = s.returnScene.Scene
	} else if err != nil {
		return "", err
	}
	if s.state.Online() && !action.Reconnect {
		return "", errors.New("当前已连接，请确认应用并重连")
	}
	scope := scene.Environment.Scope
	if !network.ScopeSupported(scope) {
		return "", errors.New("当前设备不支持此场景的代理范围")
	}
	backup := s.captureScene(d.Accounts[from], req.Focus)
	backup.ID, backup.Name = token(12), "切换前的配置"
	d.Mode, d.Scope, d.Active = scene.Environment.Mode, scope, a.ID
	oldRules := a.Overrides
	a.Choices = maps.Clone(scene.Choices)
	a.Overrides, a.Previous, a.Failover = scene.Overrides, &oldRules, scene.Failover
	if err = s.checkScene(ctx, *a, scene); err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	online := s.core != nil
	old := s.db
	if online {
		if err = s.disconnect(); err != nil {
			return "", err
		}
		s.publish()
		s.db = d
		_, err = s.connect(ctx)
	}
	if err == nil {
		err = s.save(d)
	}
	if err != nil {
		if !online {
			return "", err
		}
		cleanup := s.disconnect()
		s.db = old
		if cleanup != nil {
			return "", fmt.Errorf("场景切换失败，已恢复配置，请检查系统代理：%w", cleanup)
		}
		if s.ctx.Err() != nil {
			return "", err
		}
		retry, cancel := context.WithTimeout(s.ctx, 50*time.Second)
		defer cancel()
		if _, restart := s.connect(retry); restart != nil {
			return "", fmt.Errorf("场景切换失败，已恢复原配置，重连失败：%w", restart)
		}
		return "", fmt.Errorf("场景切换失败，已恢复原连接：%w", err)
	}
	s.returnScene = nil
	if !undo {
		s.returnScene = &insight.ReturnScene{ProfileID: old.Active, Scene: backup}
	}
	return "已应用场景 · " + scene.Name, nil
}

func (s *Service) checkScene(ctx context.Context, a account, scene insight.Scene) error {
	groups := a.offline(scene.Environment.Mode)
	if s.core != nil && s.db.Active == a.ID {
		groups = s.state.Groups
	}
	check := func(groups []Group) error {
		_, pool := PoolMembers(groups, scene.Failover.Group)
		return scene.Validate(manualGroups(groups), pool)
	}
	if s.core == nil {
		if _, _, err := config(a, scene.Environment.Mode, 7890, "127.0.0.1:9090", "", "", false); err != nil {
			return err
		}
		return check(groups)
	}
	root := filepath.Join(s.disk.dir, "core")
	dir, err := os.MkdirTemp(root, "scene-")
	if err != nil {
		return errors.New("无法创建场景校验目录")
	}
	defer os.RemoveAll(dir)
	if err = validate(ctx, s.path, dir, &a); err != nil {
		return err
	}
	if err = check(groups); err != nil && a.ID != s.db.Active {
		// Dynamic provider members are unavailable in the offline catalog.
		cfg := s.db.Settings
		cfg.Port, cfg.Scope, cfg.Mode = 0, "local", scene.Environment.Mode
		c, e := startCore(ctx, s.path, dir, a, cfg, network.BypassAdapter(), false)
		if e != nil {
			return e
		}
		defer c.stop()
		live, e := c.groups(ctx, cfg.Mode)
		if e != nil {
			return e
		}
		return check(live)
	}
	return err
}
