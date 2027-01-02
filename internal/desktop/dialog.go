package desktop

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
)

func (f *frame) dialogs() {
	if !f.opened {
		return
	}
	p, c := f.p, f.c
	title := map[string]string{"scenes": "场景模式", "scene-detail": "场景详情", "scene-create": "保存当前配置", "scene-rename": "重命名场景", "scene-delete": "删除场景", "scene-update": "更新场景", "pool": "备用节点池", "pool-nodes": "选择备用节点", "connection": "连接详情", "route": "自定义分流", "target": "测速地址", "undo": "撤销修改", "override": "配置覆写", "import": "导入订阅", "switch": "切换并重新连接", "remove": "移除订阅", "port": "混合端口", "cmd": "搜索节点或指令", "pick": "选择节点", "notifications": "通知", "quick": "快捷面板"}[f.modal]
	ui.DialogBase(c.Key("dialog-"+f.modal), &f.opened, func(back, panel ui.Element) {
		back.Background(ui.RGBA(10, 22, 42, .29))
		panel.Column().Label(title).Width(458).MaxHeight(f.h-36).Background(p.sheet).Radius(16).Clip().Border(hairline, p.border).Shadow(0, 16, 40, 0, ui.RGBA(0, 0, 0, .24))
		ui.Row(c).Height(60).Shrink(0).AlignItems(ui.Center).Padding(0, 17, 0, 20).Children(func() {
			f.text(title, 15, 600, p.ink)
			ui.Spacer(c)
			f.btn("关闭弹窗", "", closeIcon, "ghost", false, f.dismiss)
		})
		f.line()
		switch f.modal {
		case "scenes", "scene-create", "scene-rename", "scene-detail", "scene-delete", "scene-update":
			f.sceneDialog()
		case "pool":
			f.poolDialog()
		case "pool-nodes":
			f.poolNodesDialog()
		case "connection", "route", "target", "override", "undo":
			f.toolsDialog()
		case "import":
			f.importForm()
		case "cmd", "pick":
			f.commands(panel)
		case "notifications":
			if len(f.s.Events) == 0 {
				f.dialogText("暂无通知")
			} else {
				for _, v := range f.s.Events[:min(5, len(f.s.Events))] {
					f.event(v)
				}
			}
			f.footer(func() { f.btn("logs", "查看运行日志", list, "normal", false, func() { f.Navigate(4) }) })
		case "port":
			save := func() {
				n, _ := strconv.Atoi(f.port)
				if n < 1024 || n > 65535 {
					return
				}
				f.dismiss()
				f.dispatch(client.Action{Op: "port", Num: n})
			}
			ui.Column(c).Padding(20).Gap(9).Children(func() {
				f.text("HTTP / SOCKS5 端口", 13, 500, p.ink)
				f.input("new-port", &f.port).Label("混合端口").Height(36).MaxLength(5).AutoFocus().OnSubmit(save)
				f.text("请输入 1024 至 65535 之间的整数。", 12, 400, p.sub)
			})
			f.footer(func() {
				n, _ := strconv.Atoi(f.port)
				f.cancelBtn()
				f.btn("save", "保存", nil, "primary", n < 1024 || n > 65535 || f.busy(), save)
			})
		case "remove":
			name := ""
			for _, v := range f.s.Profiles {
				if v.ID == f.remove {
					name = v.Name
				}
			}
			f.dialogText("确认移除「" + name + "」？此操作会清除该订阅的节点选择、收藏和本机缓存，原始文件保持不变。")
			f.footer(func() {
				f.cancelBtn()
				f.btn("remove-ok", "确认移除", nil, "danger", f.busy() || f.s.Online(), func() { f.do("remove", f.remove); f.dismiss() })
			})
		case "switch":
			target := label(scopes, f.queued.Value)
			if f.queued.Text == "active" {
				for _, v := range f.s.Profiles {
					if v.ID == f.queued.Value {
						target = v.Name
					}
				}
			}
			hint := "这会先断开当前连接，再切换到「" + target + "」并重新连接。期间部分应用可能直连。"
			if f.queued.Value == "tun" {
				hint += " 开启 TUN 需要管理员授权。"
			}
			f.dialogText(hint)
			f.footer(func() {
				f.cancelBtn()
				f.btn("reconnect", "切换并重连", reload, "primary", f.busy() || !f.s.Online(), func() { f.dispatch(f.queued); f.dismiss() })
			})
		case "quick":
			f.dialogText(label(scopes, f.s.Scope) + " · " + label(modes, f.s.Mode))
			f.footer(func() {
				f.btn("node", "代理节点", nodes, "normal", false, func() { f.Navigate(1) })
				f.btn("settings", "系统设置", gear, "normal", false, func() { f.Navigate(settingsPage) })
			})
		}
	})
	if !f.opened {
		f.dismiss()
	}
}
func (f *frame) dialogText(value string) {
	ui.Column(f.c).Padding(20).Children(func() {
		f.paragraph(value, 14, f.p.sub)
	})
}
func (f *frame) footer(fn func()) {
	f.line()
	ui.Row(f.c).Padding(14, 20).AlignItems(ui.Center).Gap(9).Justify(ui.End).Shrink(0).Children(fn)
}
func (f *frame) cancelBtn() { f.btn("cancel", "取消", nil, "normal", false, f.dismiss) }
func (f *frame) importForm() {
	p, s, c := f.p, f.s, f.c
	add := func() {
		if f.busy() || strings.TrimSpace(f.url) == "" {
			return
		}
		f.importing = true
		f.dispatch(client.Action{Op: "import", Value: strings.TrimSpace(f.url), Text: strings.TrimSpace(f.name)})
	}
	ui.Column(c).Padding(18, 20).Gap(9).Children(func() {
		f.text("订阅名称", 13, 500, p.ink)
		f.input("name", &f.name).Height(36).Placeholder("选填，默认使用域名或文件名").Label("订阅名称").MaxLength(50).Disabled(f.busy()).OnSubmit(add)
		ui.Box(c).Height(2)
		f.text("订阅地址", 13, 500, p.ink)
		f.input("source", &f.url).Password().Placeholder("粘贴 HTTPS 订阅地址").Height(36).Label("订阅地址").MaxLength(8192).AutoFocus().Disabled(f.busy()).OnSubmit(add)
		ui.Box(c).Height(3)
		hint, col := "请使用可信的 Clash / Mihomo YAML 配置。地址和配置正文在本机加密保存。", p.sub
		if s.Busy != "" {
			hint = s.Busy + "…"
			col = p.blue
		} else if s.Problem != "" && f.importRev != s.Revision {
			hint = s.Problem
			col = p.red
		}
		ui.Row(c).Radius(9).Background(p.field).Padding(13).Gap(9).Children(func() {
			f.icon(infoIcon, 16, p.blue)
			f.paragraph(hint, 12.5, col).Grow(1).MinWidth(0)
		})
	})
	f.footer(func() {
		f.btn("file", "本地文件", folders, "ghost", f.busy(), f.openFile).Padding(0, 4)
		ui.Spacer(c)
		if f.importing && s.Busy != "" {
			f.btn("abort", "取消导入", nil, "normal", false, func() { f.do("abort", "") })
		} else {
			f.cancelBtn()
		}
		f.btn("add", "导入", plus, "primary", f.busy() || strings.TrimSpace(f.url) == "", add)
	})
}

type command struct {
	title string
	icon  *ui.SVG
	node  client.Node
	run   func()
}

func (f *frame) commands(panel ui.Element) {
	p, s, c := f.p, f.s, f.c
	pick := f.modal == "pick"
	g := f.groupView()
	hint := "输入节点名、页面或指令"
	if pick {
		hint = "搜索节点或协议"
	}
	var options []command
	add := func(v command) {
		if strings.Contains(strings.ToLower(v.title+" "+v.node.Kind), strings.ToLower(strings.TrimSpace(f.query))) {
			options = append(options, v)
		}
	}
	if !pick {
		add(command{title: "导入订阅", icon: plus, run: func() { f.open("import") }})
		if s.Active != "" {
			action := "立即连接"
			if s.Online() {
				action = "断开连接"
			}
			add(command{title: action, icon: power, run: f.Toggle})
		}
		for i, page := range pages {
			add(command{title: page.name, icon: page.icon, run: func() { f.Navigate(i) }})
		}
		if q := strings.TrimSpace(f.query); q != "" {
			for id, tab := range settingTabs {
				if tab.matches(q) {
					options = append(options, command{title: "设置 · " + tab.name, icon: tab.icon, run: func() { f.openSettingMatch(id, q) }})
				}
			}
		}
		t, ic, key := "切换深色", moon, "dark"
		if p.dark {
			t, ic, key = "切换浅色", sun, "light"
		}
		add(command{title: t, icon: ic, run: func() { f.do("theme", key) }})
	}
	if g.Kind == "Selector" {
		for _, n := range g.Nodes {
			add(command{title: n.Name, node: n, run: func() { f.choose(g, n) }})
			if len(options) >= 120 {
				break
			}
		}
	}
	if f.cursor >= len(options) {
		f.cursor = 0
	}
	if len(options) > 0 {
		if panel.OverlayShortcut(0, ui.KeyDown) {
			f.cursor = (f.cursor + 1) % len(options)
		}
		if panel.OverlayShortcut(0, ui.KeyUp) {
			f.cursor = (f.cursor + len(options) - 1) % len(options)
		}
	}
	run := func(i int) {
		if i >= len(options) || f.busy() {
			return
		}
		cb := options[i].run
		f.dismiss()
		cb()
	}
	ui.Row(c).Height(56).Padding(0, 17).Gap(10).AlignItems(ui.Center).Children(func() {
		f.icon(searchIcon, 17, p.sub)
		ui.TextInputBase(c.Key("query"), &f.query).Height(35).Grow(1).Label("快速查找").Placeholder(hint).FontSize(f.typeSize(15)).AutoFocus().OnChange(func() { f.cursor = 0 }).OnSubmit(func() { run(f.cursor) })
	})
	f.line()
	if len(options) == 0 {
		text := "没有匹配结果，试试其他关键词。"
		if pick && g.Kind != "Selector" {
			text = "此策略组由内核自动选择，请到代理节点更换策略组。"
		}
		f.dialogText(text)
	} else {
		rowH := f.density(43, 36)
		ui.Scroll(c.Key("menu")).Scrollbars(false).Height(min(f.h-245, 433, float32(len(options))*rowH+16)).Padding(8).Children(func() {
			for i, v := range options {
				b := ui.ButtonBase(c.Key("opt-"+strconv.Itoa(i))).Height(rowH).Shrink(0).Gap(10).Padding(0, 11).Radius(8).Justify(ui.Start).Label(v.title).Cursor(ui.CursorPointer)
				if i == f.cursor || b.Hovered() {
					b.Background(p.tint)
				}
				if i == f.cursor && (c.KeyDown(ui.KeyDown) || c.KeyDown(ui.KeyUp)) {
					b.ScrollIntoView()
				}
				b.Children(func() {
					if v.icon == nil {
						f.flag(v.title, 23)
					} else {
						f.icon(v.icon, 17, p.sub)
					}
					f.text(displayName(v.title), 13.5, 500, p.ink).Grow(1).MinWidth(0).Tooltip(v.title)
					if v.icon == nil {
						if g.Now == v.title {
							f.mark()
						}
						ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() { f.lat(v.node) })
					}
				}).OnClick(func() { run(i) })
			}
		})
	}
	if pick {
		f.footer(func() { f.btn("all", "全部节点", nodes, "normal", false, func() { f.Navigate(1) }) })
	}
}
