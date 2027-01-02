package desktop

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"myclash/internal/client"
	"myclash/internal/insight"
)

type poolEditor struct {
	draftPool  insight.Failover
	poolSearch string
}

func (f *frame) editPool() {
	f.profile = f.s.Active
	f.poolSearch = ""
	v := f.s.Failover
	v.Nodes = slices.Clone(v.Nodes)
	if v.Interval == 0 || v.Group == "" {
		v = insight.Failover{Interval: 60, Failures: 3, Cooldown: 180}
		for _, g := range f.s.Groups {
			current, members := client.PoolMembers(f.s.Groups, g.Name)
			if len(members) < 2 {
				continue
			}
			v.Group = g.Name
			if slices.Contains(members, current) {
				v.Nodes = []string{current}
			}
			break
		}
	}
	f.draftPool = v
	f.open("pool")
}

func watchSummary(s client.Snapshot) string {
	switch {
	case !s.Online():
		return "连接后开始检测"
	case s.Watch.Checking:
		return "正在检测节点"
	case s.Watch.Detail != "":
		return s.Watch.Detail
	default:
		return "等待检测"
	}
}

func (f *frame) failoverSettings() {
	s := f.s
	if s.Active == "" {
		return
	}
	v := s.Failover
	f.settingGroup("故障自动切换", func() {
		hint := "已关闭。当前节点连续检测失败时，可切到池内响应最快的备用节点。"
		if v.Enabled {
			hint = fmt.Sprintf("%s · %d 个节点 · 每 %d 秒检测", v.Group, len(v.Nodes), v.Interval)
		}
		f.settingRow("备用节点池", hint, func() {
			f.btn("manage-pool", "管理节点池", right, "link", f.busy(), f.editPool)
			if v.Enabled {
				f.switcher("disable-pool", "关闭自动切换", true, f.busy(), func() {
					v.Enabled = false
					f.dispatch(client.Action{Op: "failover", Value: s.Active, Failover: &v})
				})
			}
		})
		if v.Enabled {
			f.line()
			hint := watchSummary(s)
			if s.Watch.CheckedAt != 0 {
				hint = time.UnixMilli(s.Watch.CheckedAt).Format("15:04:05") + " · " + hint
			}
			f.settingRow("检测状态", hint, func() {
				f.btn("check-pool", "立即检查", pulseIcon, "normal", !s.Online() || f.busy() || s.Watch.Checking, func() { f.do("checkFailover", s.Active) })
			})
			if s.Watch.Event != "" && s.Watch.Event != s.Watch.Detail {
				f.line()
				f.settingRow("上次自动切换", time.UnixMilli(s.Watch.SwitchedAt).Format("15:04:05")+" · "+s.Watch.Event, func() {})
			}
		}
	})
}

func (f *frame) poolDialog() {
	c, s, p := f.c, f.s, f.p
	v := &f.draftPool
	var options []string
	for _, g := range s.Groups {
		if g.Kind == "Selector" {
			options = append(options, g.Name)
		}
	}
	current, members := client.PoolMembers(s.Groups, v.Group)
	selected := v.Pool(members)
	hint := "池外选择会暂停检测。未测通任何备用节点时保留当前选择。"
	if len(members) < 2 {
		hint = "请选有至少两个实际节点的手动策略组。"
	} else if !slices.Contains(selected, current) {
		hint = "当前选择不在节点池内，选中池内节点后开始检测。"
	}
	ui.Column(c).Padding(12, 20).Gap(10).Children(func() {
		row := func(label string, controls func()) {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				f.text(label, 13, 500, p.ink).MinWidth(0)
				ui.Spacer(c)
				controls()
			})
		}
		row("故障自动切换", func() {
			f.switcher("pool-enabled", "启用自动切换", v.Enabled, false, func() { v.Enabled = !v.Enabled })
		})
		f.paragraph("仅对当前订阅生效，连接后使用测速地址检测。自动切换只影响新连接，重连后恢复手动选择。", 12, p.sub)
		row("手动策略组", func() {
			if len(options) > 0 {
				ui.Select(c.Key("pool-group"), &v.Group, options).Width(250).Height(30).Label("选择手动策略组").OnChange(func() {
					f.poolSearch = ""
					v.Nodes = nil
					name, items := client.PoolMembers(s.Groups, v.Group)
					if slices.Contains(items, name) {
						v.Nodes = []string{name}
					}
				})
			} else {
				f.text("暂无手动策略组", 12, 400, p.muted)
			}
		})
		row(fmt.Sprintf("已选 %d / %d", len(selected), insight.PoolLimit), func() {
			f.btn("pool-fav", "加入常用", nil, "link", len(s.Favorites) == 0, func() {
				next := slices.Clone(selected)
				for _, n := range members {
					if len(next) < insight.PoolLimit && slices.Contains(s.Favorites, n) && !slices.Contains(next, n) {
						next = append(next, n)
					}
				}
				v.Nodes = next
			})
			f.btn("pool-clear", "清空", nil, "ghost", len(selected) == 0, func() { v.Nodes = nil })
			f.btn("pool-pick", "选择节点", right, "normal", len(members) == 0, func() { f.open("pool-nodes") })
		})
		f.paragraph(hint, 12, p.muted)
		f.line()
		option := func(id, label string, field *int, values []int, unit string, scale int) {
			var opts []string
			for _, n := range values {
				opts = append(opts, strconv.Itoa(n/scale)+" "+unit)
			}
			value := strconv.Itoa(*field/scale) + " " + unit
			row(label, func() {
				ui.Select(c.Key(id), &value, opts).Width(126).Height(30).Label(label).OnChange(func() {
					if i := slices.Index(opts, value); i >= 0 {
						*field = values[i]
					}
				})
			})
		}
		option("pool-every", "检测间隔", &v.Interval, []int{30, 60, 180, 300}, "秒", 1)
		option("pool-fail", "连续失败后切换", &v.Failures, []int{2, 3, 5}, "次", 1)
		option("pool-cool", "切换冷却时间", &v.Cooldown, []int{60, 180, 300, 600}, "分钟", 60)
		row("冷却后首选节点连续两次恢复时回切", func() {
			f.switcher("pool-restore", "恢复后回切", v.Restore, false, func() { v.Restore = !v.Restore })
		})
	})
	f.footer(func() {
		next := *v
		next.Nodes = selected
		if next.Enabled && len(selected) < 2 {
			f.text("至少选择两个节点", 12, 400, p.amber)
			ui.Spacer(c)
		}
		f.cancelBtn()
		f.btn("save-pool", "保存", nil, "primary", f.busy() || s.Active != f.profile || next.Validate(members) != nil, func() {
			f.dispatch(client.Action{Op: "failover", Value: f.profile, Failover: &next})
			f.dismiss()
		})
	})
}

func (f *frame) poolNodesDialog() {
	v, c, p := &f.draftPool, f.c, f.p
	current, members := client.PoolMembers(f.s.Groups, v.Group)
	selected := v.Pool(members)
	ui.Column(c).Padding(10, 20).Children(func() {
		f.input("pool-find", &f.poolSearch).Placeholder("搜索节点").Height(32).Label("搜索备用节点")
	})
	ui.Scroll(c.Key("pool-members")).Scrollbars(false).Height(min(335, f.h-230, max(96, 40*float32(len(members))))).Padding(0, 20).Children(func() {
		count := 0
		query := strings.ToLower(strings.TrimSpace(f.poolSearch))
		for i, n := range members {
			if !strings.Contains(strings.ToLower(n), query) {
				continue
			}
			count++
			on := slices.Contains(selected, n)
			ui.Row(c).Height(40).AlignItems(ui.Center).Gap(8).Children(func() {
				f.text(n, 13, 500, p.ink).Grow(1).MinWidth(0).Tooltip(n)
				if n == current {
					f.text("当前", 12, 500, p.blue)
				}
				f.switcher("pool-item-"+strconv.Itoa(i), "备用节点 "+n, on, !on && len(selected) >= insight.PoolLimit, func() {
					if on {
						v.Nodes = slices.DeleteFunc(slices.Clone(selected), func(item string) bool { return item == n })
					} else {
						v.Nodes = append(slices.Clone(selected), n)
					}
				})
			})
		}
		if count == 0 {
			f.text("没有匹配的节点", 13, 400, p.muted)
		}
	})
	f.footer(func() {
		f.text(fmt.Sprintf("已选 %d / %d", len(selected), insight.PoolLimit), 12, 500, p.sub)
		ui.Spacer(c)
		f.btn("pool-done", "完成", nil, "primary", false, func() { f.open("pool") })
	})
}
