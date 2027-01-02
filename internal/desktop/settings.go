package desktop

import (
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
)

type settingsState struct {
	from, tab        int
	collapsed        bool
	search           string
	loaded           bool
	last             client.Settings
	savedUntil       time.Time
	fonts            []string
	revealTypography bool
}

// Keep workspace shortcuts temporary. Only changes made in settings replace
// their saved defaults, and only after the service publishes a successful save.
func (a *App) syncPreferences(s client.Snapshot) {
	if s.Busy != "" || s.Locked {
		return
	}
	v := &a.prefs
	if !v.loaded || v.last.CompactSidebar != s.CompactSidebar {
		a.collapsed = s.CompactSidebar
	}
	if !v.loaded || v.last.LongChart != s.LongChart {
		a.longRange = s.LongChart
	}
	if v.loaded && a.Page == settingsPage && s.Problem == "" && v.last != s.Settings && s.Active == v.last.Active {
		v.savedUntil = time.Now().Add(2200 * time.Millisecond)
	}
	v.loaded, v.last = true, s.Settings
}

type settingTab struct {
	group, name, keywords string
	icon                  *ui.SVG
	render                func(*frame)
}

var (
	backIcon       = stroke("M15 5l-7 7 7 7")
	appearanceIcon = stroke("M4 4h16a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2M8 21h8M12 18v3M12 4v14")
	keyboardIcon   = stroke("M4 5h16a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2M6 9h.5M10 9h.5M14 9h.5M18 9h.1M6 12h.5M10 12h.5M14 12h.5M18 12h.1M8 15.5h8")
	terminalIcon   = stroke("M4 4h16a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2M6 9l3 3-3 3M12 15h5")
	pulseIcon      = stroke("M2 12h5l3-8 4 16 3-8h5")
)

const (
	appearanceTab = iota
	shortcutsTab
	proxyTab
	portsTab
	subscriptionTab
	diagnosticsTab
	aboutTab
)

var settingTabs = [...]settingTab{
	appearanceTab:   {"偏好设置", "通用与外观", "主题 深色 浅色 跟随系统 布局与显示 悬浮卡片布局 顶栏 间距 圆角 floating canvas 界面密度 舒适 紧凑 density comfortable compact 侧栏 折叠 收起 图标 动画 减少动态效果 流量图 时间范围 工作台 general theme appearance " + typographyKeywords, appearanceIcon, (*frame).appearanceSettings},
	shortcutsTab:    {"偏好设置", "快捷键", "键盘 热键 指令 搜索 快捷操作 快速连接 shortcuts keyboard cmd", keyboardIcon, (*frame).shortcutSettings},
	proxyTab:        {"网络与订阅", "代理与路由", "代理范围 系统代理 TUN 模式 规则 全局 直连 虚拟网卡 分流 自定义规则 域名 配置覆写 DNS 测速地址 场景 工作 影音 游戏 故障 自动切换 备用节点池 回切 proxy route", globe, (*frame).proxySettings},
	portsTab:        {"网络与订阅", "端口与终端", "本地端口 混合端口 地址 复制 命令 HTTP HTTPS SOCKS5 shell port terminal 127.0.0.1", terminalIcon, (*frame).portSettings},
	subscriptionTab: {"网络与订阅", "订阅更新", "每天 自动更新 远程 刷新 配置文件 导入 管理 subscription update", cloud, (*frame).subscriptionSettings},
	diagnosticsTab:  {"支持与关于", "诊断与恢复", "连接 异常 运行日志 故障 排查 恢复系统代理 Mihomo 内核 状态 日志 网络检测 出口 IP IPv6 网站 logs diagnostics", pulseIcon, (*frame).diagnosticSettings},
	aboutTab:        {"支持与关于", "关于 myclash", "版本 系统 架构 开源许可 第三方 版权 MyGo 内核 Mihomo about version license", infoIcon, (*frame).aboutSettings},
}

func (t settingTab) matches(query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	return q == "" || strings.Contains(strings.ToLower(t.name+" "+t.keywords), q) || strings.HasPrefix(t.group, q)
}

func (a *App) openSetting(id int) {
	a.prefs.tab, a.prefs.search = id, ""
	a.prefs.savedUntil = time.Time{}
	a.Navigate(settingsPage)
}

func (a *App) openSettingMatch(id int, query string) {
	q := strings.ToLower(strings.TrimSpace(query))
	a.prefs.revealTypography = id == appearanceTab && q != "" && strings.Contains(typographyKeywords, q)
	a.openSetting(id)
}

func (a *App) backToWorkspace() {
	a.prefs.search = ""
	a.prefs.savedUntil = time.Time{}
	a.Page = a.prefs.from
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

func (f *frame) settingsSidebar(width float32, focus bool) {
	c, p, v := f.c, f.p, &f.prefs
	if v.collapsed {
		ui.Box(c).Width(width).Shrink(0)
		return
	}
	ui.Column(c.Key("settings-sidebar")).Width(width).Shrink(0).Padding(0, 12, 10, 12).Children(func() {
		ui.Row(c).Height(topBarHeight).Shrink(0).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			f.btn("收起设置侧栏", "", panel, "ghost", false, func() { v.collapsed = true }).Tooltip("收起设置侧栏  ⌘ B")
		})
		f.btn("settings-back", "返回工作台", backIcon, "ghost", false, f.backToWorkspace).Justify(ui.Start).Padding(0, 8).Tooltip("返回工作台  Esc")
		ui.Box(c).Height(10).Shrink(0)
		bg := p.sheet.Alpha(.74)
		if p.dark {
			bg = p.field
		}
		box := ui.Row(c).Height(33).Shrink(0).AlignItems(ui.Center).Background(bg).Radius(8).Padding(0, 6, 0, 10).Gap(7).Border(hairline, p.border)
		box.Children(func() {
			f.icon(searchIcon, 15, p.muted)
			input := ui.TextInputBase(c.Key("settings-query"), &v.search).Grow(1).MinWidth(0).Height(30).FontSize(f.typeSize(13)).Placeholder("搜索设置").Label("搜索设置").PlaceholderColor(p.muted).OnSubmit(func() {
				if strings.TrimSpace(v.search) == "" {
					return
				}
				for i, tab := range settingTabs {
					if tab.matches(v.search) {
						f.openSettingMatch(i, v.search)
						return
					}
				}
			})
			if focus {
				input.Focus()
			}
			if input.Focused() {
				box.BorderColor(p.blue)
			}
			if v.search != "" {
				f.btn("清除设置搜索", "", closeIcon, "ghost", false, func() { v.search = "" }).Size(22, 22)
			}
		})
		ui.Box(c).Height(7).Shrink(0)
		ui.Scroll(c.Key("settings-nav")).Grow(1).MinHeight(0).Scrollbars(false).Gap(2).Children(func() {
			group := ""
			for i, tab := range settingTabs {
				if !tab.matches(v.search) {
					continue
				}
				if group != tab.group {
					h := f.density(39, 33)
					if group == "" {
						h = f.density(30, 26)
					}
					group = tab.group
					ui.Row(c).Height(h).Shrink(0).AlignItems(ui.End).Padding(0, 10, 6, 10).Children(func() { f.text(group, 11.5, 500, p.muted) })
				}
				b := ui.ButtonBase(c.Key("pref-"+strconv.Itoa(i))).Height(f.density(35, 30)).Radius(8).Gap(10).Padding(0, 10).Label(tab.name).Justify(ui.Start).Cursor(ui.CursorPointer)
				col, ic, weight := p.sub, p.sub, 400
				if i == v.tab {
					b.Background(p.active)
					col, ic, weight = p.blue, p.blue, 600
				} else if b.Hovered() {
					b.Background(p.active.Alpha(.6))
				}
				b.Children(func() {
					f.icon(tab.icon, 17, ic)
					f.text(tab.name, 13.5, weight, col).MinWidth(0)
					if i == diagnosticsTab && f.s.Pending {
						ui.Spacer(c)
						ui.Box(c).Size(7, 7).Radius(4).Background(p.red)
					}
				}).OnClick(func() { f.openSettingMatch(i, v.search) })
			}
			if group == "" {
				ui.Column(c).Padding(22, 0).AlignItems(ui.Center).Gap(10).Children(func() {
					f.text("未找到相关设置", 13, 400, p.muted)
					f.btn("reset-filter", "显示全部设置", nil, "link", false, func() { v.search = "" })
				})
			}
		})
	})
}

func (f *frame) settingsHeader() {
	c, p, v := f.c, f.p, &f.prefs
	tab := settingTabs[v.tab]
	left, rightPad := f.pad, float32(18)
	if f.s.FloatingCanvas {
		left, rightPad = 10, 8
	}
	if v.collapsed && runtime.GOOS == "darwin" {
		left = 84
	}
	ui.Row(c.Key("settings-head")).Height(topBarHeight).Shrink(0).Padding(0, rightPad, 0, left).AlignItems(ui.Center).Gap(8).Children(func() {
		if v.collapsed {
			f.btn("展开设置侧栏", "", panel, "ghost", false, func() { v.collapsed = false }).Tooltip("展开设置侧栏  ⌘ B")
		}
		f.icon(tab.icon, 16, p.sub)
		f.text("设置", 13, 400, p.sub)
		f.icon(right, 12, p.muted)
		f.text(tab.name, 13.5, 600, p.ink)
		ui.Spacer(c)
		if remaining := time.Until(v.savedUntil); remaining > 0 && !f.busy() && f.s.Problem == "" {
			ui.Row(c).Height(24).Radius(12).Background(p.green.Alpha(.09)).Padding(0, 10).Gap(4).AlignItems(ui.Center).Children(func() {
				f.icon(check, 14, p.green)
				f.text("已保存", 12, 500, p.green)
			})
			c.After(remaining)
		}
		f.btn("关闭设置", "", closeIcon, "ghost", false, f.backToWorkspace).Tooltip("返回工作台  Esc")
	})
}

func (f *frame) settingsBody(topPad float32) {
	c := f.c
	tab := settingTabs[f.prefs.tab]
	f.w = min(f.w, 760)
	gap := f.density(20, 14)
	if f.shortAppearance() {
		gap = min(gap, 15)
	}
	ui.Scroll(c.Key("settings-body-"+strconv.Itoa(f.prefs.tab))).Grow(1).MinHeight(0).Scrollbars(false).Padding(topPad, f.pad, 26, f.pad).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(760).AlignSelf(ui.Center).Shrink(0).Gap(gap).Children(func() {
			tab.render(f)
		})
	})
}

// Each section shares the same inset and separators, including at 900×600.
func (f *frame) settingGroup(title string, body func()) ui.Element {
	return ui.Column(f.c).Shrink(0).Gap(f.density(10, 7)).Children(func() {
		f.text(title, 15, 600, f.p.ink)
		f.panelBox().Padding(0, 18).Children(body)
	})
}

func (f *frame) settingRow(title, hint string, control func()) {
	c, p := f.c, f.p
	height, pad := f.density(65, 54), f.density(12, 7)
	if f.h < 660 || f.shortAppearance() {
		height, pad = min(height, 60), min(pad, 9)
	}
	ui.Row(c).MinHeight(height).Padding(pad, 0).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(f.density(4, 3)).Children(func() {
			f.text(title, 13.5, 500, p.ink).MinWidth(0).Tooltip(title)
			if hint != "" {
				f.paragraph(hint, 12.5, p.muted)
			}
		})
		control()
	})
}

func (f *frame) settingSwitch(id, title, hint string, on bool) {
	row := ui.SwitchBase(f.c.Key(id), &on).Column().AlignItems(ui.Stretch).Label(title).Cursor(ui.CursorPointer).Disabled(f.busy())
	row.Children(func() {
		f.settingRow(title, hint, func() { f.switchTrack(ui.Row(f.c), on, row.Hovered() && !f.busy()) })
	}).OnChange(func() {
		value := "off"
		if on {
			value = "on"
		}
		f.do(id, value)
	})
}
