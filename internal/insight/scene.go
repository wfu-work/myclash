package insight

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Only settings that affect routing belong in a scene. Ports, credentials,
// subscription bodies, measurement history and presentation stay independent.
type Environment struct {
	Mode        string   `json:"mode"`
	Scope       string   `json:"scope"`
	Access      string   `json:"access,omitempty"`
	Packages    []string `json:"packages,omitempty"`
	BypassLAN   bool     `json:"bypassLan,omitempty"`
	IPv6        bool     `json:"ipv6,omitempty"`
	AppendProxy bool     `json:"appendProxy,omitempty"`
}

type Scene struct {
	ID, Name, Focus string
	Environment     Environment
	Choices         map[string]string
	Overrides       Overrides
	Failover        Failover
}

type SceneSummary struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	ProfileID   string      `json:"profileId"`
	Environment Environment `json:"environment"`
	Group       string      `json:"group"`
	Node        string      `json:"node"`
	Groups      int         `json:"groups"`
	Rules       int         `json:"rules"`
	DNS         string      `json:"dns"`
	Final       string      `json:"final"`
	Automatic   bool        `json:"automatic"`
	Previous    bool        `json:"previous"`
	Matches     bool        `json:"matches"`
}

type SceneEdit struct {
	Op          string      `json:"op"`
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	ProfileID   string      `json:"profileId"`
	Focus       string      `json:"focus"`
	Environment Environment `json:"environment"`
}

type ReturnScene struct {
	ProfileID string
	Scene     Scene
}

func Capture(env Environment, focus string, choices map[string]string, o Overrides, f Failover) Scene {
	env.Packages = slices.Clone(env.Packages)
	slices.Sort(env.Packages)
	f.Nodes = slices.Clone(f.Nodes)
	o.Rules = slices.Clone(o.Rules)
	if env.Mode == "global" {
		focus = "GLOBAL"
	}
	return Scene{Focus: focus, Environment: env, Choices: maps.Clone(choices), Overrides: o, Failover: f}
}

func (s Scene) Summary(profile string, current *Scene, previous bool) SceneSummary {
	summary := SceneSummary{ID: s.ID, Name: s.Name, ProfileID: profile, Environment: s.Environment, Group: s.Focus,
		Node: s.Choices[s.Focus], Groups: len(s.Choices), DNS: s.Overrides.DNS, Final: s.Overrides.Final, Automatic: s.Failover.Enabled, Previous: previous}
	for _, rule := range s.Overrides.Rules {
		if !rule.Disabled {
			summary.Rules++
		}
	}
	if current != nil {
		o, f := current.Overrides, current.Failover
		summary.Matches = maps.Equal(s.Choices, current.Choices) && s.Overrides.DNS == o.DNS && s.Overrides.Final == o.Final && slices.Equal(s.Overrides.Rules, o.Rules) &&
			s.Failover.Enabled == f.Enabled && s.Failover.Group == f.Group && s.Failover.Interval == f.Interval && s.Failover.Failures == f.Failures && s.Failover.Cooldown == f.Cooldown && s.Failover.Restore == f.Restore && slices.Equal(s.Failover.Nodes, f.Nodes)
	}
	return summary
}

func FindScene(scenes []Scene, id string) (Scene, error) {
	for _, v := range scenes {
		if id != "" && v.ID == id {
			return v, nil
		}
	}
	return Scene{}, errors.New("场景已更改，请重新打开")
}

// Replace snapshots on update. Renaming never captures unrelated settings.
func EditScenes(scenes []Scene, a SceneEdit, current Scene, newID string) ([]Scene, error) {
	idx := slices.IndexFunc(scenes, func(v Scene) bool { return v.ID == a.ID && a.ID != "" })
	if a.Op != "create" && idx < 0 {
		return nil, errors.New("场景不存在，请重新打开")
	}
	out := slices.Clone(scenes)
	if a.Op == "delete" {
		return slices.Delete(out, idx, idx+1), nil
	}
	name := strings.TrimSpace(a.Name)
	if name == "" || utf8.RuneCountInString(name) > 32 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return nil, errors.New("场景名称需为 1 到 32 个字符")
	}
	for i, v := range out {
		if i != idx && strings.EqualFold(name, v.Name) {
			return nil, errors.New("此订阅已有同名场景")
		}
	}
	switch a.Op {
	case "create":
		if a.ID != "" || newID == "" {
			return nil, errors.New("场景标识无效")
		}
		current.ID, current.Name = newID, name
		out = append(out, current)
	case "rename":
		out[idx].Name = name
	case "update":
		current.ID, current.Name = a.ID, name
		out[idx] = current
	default:
		return nil, errors.New("未知场景操作")
	}
	return out, nil
}

// Validate against today's subscription, never silently replace a missing
// exit with the first item or a direct connection.
func (s Scene) Validate(members map[string][]string, pool []string) error {
	if s.Environment.Mode != "rule" && s.Environment.Mode != "global" && s.Environment.Mode != "direct" {
		return errors.New("场景路由模式无效")
	}
	for group, node := range s.Choices {
		if node == "" || !slices.Contains(members[group], node) {
			return fmt.Errorf("策略组「%s」中找不到「%s」，请重新选择节点并更新场景", group, node)
		}
	}
	if s.Failover.Enabled {
		f := s.Failover
		f.Nodes = f.Pool(pool)
		if err := f.Validate(pool); err != nil {
			return errors.New("场景的备用节点不足，请更新场景")
		}
	}
	return nil
}
