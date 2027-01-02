package desktop

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"myclash/internal/client"
	"myclash/internal/insight"
)

var sceneIcon = stroke("M12 3 2 8l10 5 10-5-10-5ZM2 12l10 5 10-5M2 16l10 5 10-5")

type sceneEditor struct {
	sceneSource, sceneName string
	sceneDraft             insight.SceneSummary
}

func (f *frame) openScenes() {
	f.sceneSource = f.s.Active
	f.open("scenes")
}

func (f *frame) sceneProfile(id string) string {
	for _, p := range f.s.Profiles {
		if p.ID == id {
			return p.Name
		}
	}
	return "订阅已移除"
}

func sceneRoute(env insight.Environment) string {
	return label(modes, env.Mode) + " · " + label(scopes, env.Scope)
}

func (f *frame) sceneDialog() {
	c, s, p := f.c, f.s, f.p
	if s.Active != f.sceneSource {
		f.dialogText("当前订阅已变更，请重新打开场景。")
		return
	}
	if f.modal == "scenes" {
		if len(s.Scenes) == 0 {
			f.dialogText("还没有场景。先选好订阅、节点和路由，再将当前配置保存为工作、影音等场景。")
		} else {
			ui.Scroll(c.Key("scene-list")).Scrollbars(false).Height(min(336, f.h-190, 64*float32(len(s.Scenes)))).Padding(0, 20).Children(func() {
				for _, item := range s.Scenes {
					ui.Row(c.Key(item.ID)).Height(64).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
							f.text(item.Name, 14, 600, p.ink).MinWidth(0).Tooltip(item.Name)
							line := f.sceneProfile(item.ProfileID) + " · " + sceneRoute(item.Environment)
							if item.Node != "" && item.Environment.Mode != "direct" {
								line += " · " + item.Node
							}
							f.text(line, 12, 400, p.sub).MinWidth(0).Tooltip(line)
						})
						if item.Matches {
							f.text("与当前一致", 12, 500, p.blue)
						}
						btn := "查看"
						if item.Previous {
							btn = "恢复"
						}
						f.btn("detail-"+item.ID, btn, right, "link", false, func() {
							f.sceneDraft = item
							f.sceneName = item.Name
							f.open("scene-detail")
						})
					})
				}
			})
		}
		f.footer(func() {
			f.btn("save-scene", "保存当前配置", plus, "primary", f.busy(), func() {
				f.sceneDraft = insight.SceneSummary{ProfileID: s.Active}
				f.sceneName = ""
				f.open("scene-create")
			})
		})
		return
	}
	item := f.sceneDraft
	back := func() {
		if f.modal == "scene-create" || f.modal == "scene-detail" {
			f.open("scenes")
		} else {
			f.open("scene-detail")
		}
	}
	send := func(op string) {
		edit := &insight.SceneEdit{Op: op, ID: item.ID, ProfileID: item.ProfileID, Name: item.Name, Focus: f.groupView().Name}
		if op == "create" || op == "rename" {
			edit.Name = strings.TrimSpace(f.sceneName)
		}
		f.dismiss()
		f.dispatch(client.Action{Op: "scene", Value: f.sceneSource, Scene: edit, Reconnect: op == "apply" && s.Online()})
	}
	op := strings.TrimPrefix(f.modal, "scene-")
	confirm, style := "保存", "primary"
	disabled := f.busy()
	switch op {
	case "create", "rename":
		ui.Column(c).Padding(16, 20).Gap(12).Children(func() {
			if op == "create" {
				summary := f.sceneProfile(s.Active) + " · " + label(modes, s.Mode) + " · " + label(scopes, s.Scope)
				f.text(summary, 13, 500, p.ink).MinWidth(0).Tooltip(summary)
				f.paragraph("一同保存手选节点、分流规则、DNS 覆写和备用节点池。", 13, p.sub)
			}
			f.input("scene-name", &f.sceneName).Height(36).Label("场景名称").Placeholder("输入场景名称").MaxLength(32).AutoFocus()
			ui.Row(c).Gap(8).Children(func() {
				for _, name := range []string{"工作", "影音", "游戏", "日常"} {
					f.btn("name-"+name, name, nil, "normal", false, func() { f.sceneName = name })
				}
			})
		})
		disabled = disabled || strings.TrimSpace(f.sceneName) == ""
	case "delete":
		confirm, style = "确认删除", "danger"
		f.dialogText("删除场景「" + item.Name + "」？当前配置与订阅将保留。")
	case "update":
		confirm = "确认更新"
		f.dialogText("用当前配置覆盖「" + item.Name + "」的节点、路由、分流和备用节点池？")
	case "detail":
		op, confirm = "apply", "应用场景"
		hint := "应用后保持未连接。"
		if s.Online() {
			confirm = "应用并重连"
			hint = "将断开并重新连接，期间部分流量可能直连。"
		}
		if item.Previous {
			hint += " 恢复后此记录将清除。"
		}
		ui.Scroll(c.Key("scene-preview")).Scrollbars(false).Height(min(f.h-268, 276)).Padding(0, 20).Children(func() {
			f.field("场景", item.Name)
			f.field("订阅", f.sceneProfile(item.ProfileID))
			f.field("路由与范围", sceneRoute(item.Environment))
			node := item.Group + " → " + item.Node
			if item.Node == "" {
				node = "跟随订阅"
			}
			if item.Environment.Mode == "direct" {
				node = "全部直连"
			}
			f.field(fmt.Sprintf("手选节点 · %d 组", item.Groups), node)
			f.field(fmt.Sprintf("分流 · %d 条", item.Rules), "默认 "+inherited(item.Final)+" · DNS "+inherited(item.DNS))
			pool := "关闭"
			if item.Automatic {
				pool = "开启"
			}
			f.field("故障自动切换", pool)
		})
		ui.Column(c).Padding(9, 20, 14, 20).Gap(8).Children(func() {
			if !item.Previous {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					f.btn("rename-scene", "重命名", nil, "link", disabled, func() { f.sceneName = item.Name; f.open("scene-rename") }).Padding(0, 4)
					if item.ProfileID == s.Active {
						f.btn("update-scene", "用当前配置更新", nil, "link", disabled, func() { f.open("scene-update") })
					}
					ui.Spacer(c)
					f.btn("delete-scene", "删除", nil, "danger", disabled, func() { f.open("scene-delete") })
				})
			}
			f.paragraph(hint, 12.5, p.sub)
		})
	}
	f.footer(func() {
		f.btn("back-scenes", "返回", nil, "normal", false, back)
		f.btn("submit-scene", confirm, nil, style, disabled, func() { send(op) })
	})
}
