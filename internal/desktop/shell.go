// Package desktop renders a MyGo GPU view from immutable service snapshots.
package desktop

import (
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
)

type Backend interface {
	View() client.Snapshot
	Dispatch(client.Action)
}

type App struct {
	sceneEditor
	poolEditor
	toolsState
	prefs settingsState

	modal, detail, query, lastProfile      string
	opened, onlyFav, longRange, unread     bool
	queued                                 client.Action
	cursor                                 int
	TrayPanel                              func()
	importRev                              uint64
	fastest                                bool
	lastNotice, lastProblem                string
	Backend                                Backend
	Window                                 *mygo.Window
	Page                                   int
	collapsed                              bool
	url, name, filter, group, port, remove string
	pageNum                                int
	importing                              bool
	message, dismissed                     string
	until                                  time.Time
}

// MyGo snaps borders to at least one device pixel, including at 1×.
const (
	hairline             = 0.5
	topBarHeight float32 = 49
	cardInset    float32 = 6
	cardRadius   float32 = 10
)

type palette struct {
	dark                                                                                                       bool
	shell, sheet, card, ink, sub, muted, line, active, blue, green, red, tint, sky, field, border, amber, teal ui.Color
}

func colors(dark bool) palette {
	h := ui.Hex
	if dark {
		return palette{true, h("#222936"), h("#222428"), h("#292C32"), h("#F1F4FA"), h("#B6BEC9"), h("#969FAE"), h("#353940"), h("#304762"), h("#64A7FF"), h("#5DE0AE"), h("#FF837E"), h("#243954"), h("#233857"), h("#30333A"), h("#404550"), h("#E9B053"), h("#37D4BE")}
	}
	return palette{false, h("#EAF1FA"), h("#FFFFFF"), h("#FFFFFF"), h("#1E222A"), h("#586170"), h("#697485"), h("#ECEFF3"), h("#D9EAFF"), h("#0570F6"), h("#067C53"), h("#D24040"), h("#F0F7FF"), h("#E8F2FF"), h("#F3F5F8"), h("#E1E6ED"), h("#A66B0F"), h("#0AAE9D")}
}

type frame struct {
	*App
	c              *ui.Context
	p              palette
	s              client.Snapshot
	w, h, pad, gap float32
	bodyH          float32
}

// Density changes spacing independently of window size and sidebar mode.
func (f *frame) density(comfortable, compact float32) float32 {
	if f.s.CompactDensity {
		return compact
	}
	return comfortable
}

type option struct{ key, label string }

var modes = []option{{"rule", "规则"}, {"global", "全局"}, {"direct", "直连"}}
var scopes = []option{{"local", "本地端口"}, {"system", "系统代理"}, {"tun", "TUN 模式"}}
var themes = []option{{"auto", "跟随系统"}, {"light", "浅色"}, {"dark", "深色"}}

func label(opts []option, key string) string {
	for _, v := range opts {
		if v.key == key {
			return v.label
		}
	}
	return "—"
}

const settingsPage = 5

var pages = []struct {
	name string
	icon *ui.SVG
}{
	{"连接概览", overview}, {"代理节点", nodes}, {"订阅管理", folders}, {"活动连接", chart}, {"运行日志", list}, {"系统设置", gear},
}

func (a *App) Navigate(page int) {
	a.dismiss()
	if page == settingsPage {
		if a.Page != settingsPage {
			a.prefs.from = a.Page
			a.prefs.search = ""
			a.prefs.collapsed = false
		}
	} else {
		a.detail = ""
		a.filter = ""
		a.pageNum = 0
	}
	a.Page = page
	a.remove = ""
	a.port = ""
	if a.Window != nil {
		a.Window.Invalidate()
	}
}
func (a *App) feedback(msg string) {
	a.message = msg
	a.until = time.Now().Add(2600 * time.Millisecond)
}
func (a *App) dispatch(act client.Action) {
	if act.Op == "import" || act.Op == "file" {
		a.importRev = a.Backend.View().Revision
	}
	a.dismissed = ""
	a.message = ""
	a.Backend.Dispatch(act)
}
func (a *App) Toggle() {
	v := a.Backend.View()
	if v.Busy != "" || v.Locked {
		return
	}
	if v.Online() {
		a.dispatch(client.Action{Op: "stop"})
		return
	}
	if v.Active == "" {
		a.open("import")
		return
	}
	a.dispatch(client.Action{Op: "connect"})
}
func (f *frame) do(op, value string) {
	f.dispatch(client.Action{Op: op, Value: value})
}
func (f *frame) paragraph(s string, size float32, col ui.Color) ui.Element {
	return ui.Text(f.c, s).Lang("zh-Hans").FontSize(f.typeSize(size)).TextColor(col)
}
func (f *frame) text(s string, size float32, weight int, col ui.Color) ui.Element {
	return f.paragraph(s, size, col).FontWeight(weight).SingleLine()
}
func (f *frame) icon(i *ui.SVG, size float32, col ui.Color) {
	if i != nil {
		ui.Icon(f.c, i).FontSize(size).TextColor(col).Shrink(0)
	}
}
func (f *frame) line() ui.Element {
	return ui.Box(f.c).Height(1).Shrink(0).BorderWidth(hairline, 0, 0, 0).BorderColor(f.p.line)
}

func (f *frame) verticalLine(height float32) {
	ui.Box(f.c).Size(1, height).Shrink(0).BorderWidth(0, 0, 0, hairline).BorderColor(f.p.line)
}

func (f *frame) input(id string, value *string) ui.Element {
	return ui.TextInput(f.c.Key(id), value).BorderWidth(hairline)
}

func (f *frame) btn(id, label string, ic *ui.SVG, style string, disabled bool, fn func()) ui.Element {
	p, c := f.p, f.c
	b := ui.ButtonBase(c.Key(id)).Height(32).Shrink(0).Radius(8).Padding(0, 12).Gap(6).Cursor(ui.CursorPointer).Disabled(disabled)
	if label == "" {
		b.Width(30).Padding(0).Label(id)
	} else {
		b.Label(label)
	}
	bg, fg := p.card, p.ink
	switch style {
	case "primary":
		bg = ui.Hex("#0878F9")
		fg = ui.Hex("#FFFFFF")
	case "ghost":
		bg = ui.Transparent
		fg = p.sub
	case "link":
		bg = ui.Transparent
		fg = p.blue
	case "danger":
		bg = p.red.Alpha(.1)
		fg = p.red
	default:
		b.Border(hairline, p.border).Shadow(0, 1, 2, 0, p.ink.Alpha(.045))
	}
	if !disabled {
		if b.Hovered() {
			if style == "primary" {
				bg = ui.Hex("#0069E8")
			} else {
				bg = p.active
			}
		}
		if b.Pressed() {
			if style == "primary" {
				bg = ui.Hex("#005CCA")
			} else {
				bg = p.border
			}
		}
	}
	b.Background(bg).Children(func() {
		after := label != "" && (ic == right || ic == down)
		if !after {
			f.icon(ic, 16, fg)
		}
		if label != "" {
			f.text(label, 13, 500, fg)
		}
		if after {
			f.icon(ic, 14, fg)
		}
	}).OnClick(fn)
	return b
}
func (f *frame) segments(op string, options []option, value string, width float32, locked bool) {
	p, c := f.p, f.c
	ui.Row(c.Key("segments-" + op)).Padding(3).Radius(8).Background(p.field).Children(func() {
		for _, o := range options {
			b := ui.ButtonBase(c.Key(o.key)).Size(width, 26).Radius(6).Label(o.label).Cursor(ui.CursorPointer).Disabled(locked)
			col := p.sub
			if value == o.key {
				b.Background(p.sheet).Border(hairline, p.line).Shadow(0, 1, 2, 0, ui.RGBA(5, 17, 35, .13))
				col = p.ink
			} else if b.Hovered() {
				b.Background(p.sheet.Alpha(.48))
			}
			b.Children(func() { f.text(o.label, 12.5, 500, col) }).OnClick(func() {
				if value != o.key {
					if op == "mode" {
						f.group = ""
						f.pageNum = 0
					}
					if op == "scope" {
						f.requestSwitch(op, o.key)
					} else {
						f.do(op, o.key)
					}
				}
			})
		}
	})
}
func (f *frame) nav(i int, compact bool) {
	c, p := f.c, f.p
	item := pages[i]
	b := ui.ButtonBase(c.Key("nav"+strconv.Itoa(i))).Height(f.density(39, 33)).Radius(9).Padding(0, 12).Gap(12).Label(item.name).Cursor(ui.CursorPointer)
	col, ic, weight := p.sub, p.sub, 500
	if f.Page == i {
		b.Background(p.active)
		ic, col = p.blue, p.blue
		weight = 600
	} else if b.Hovered() {
		b.Background(p.active.Alpha(.56))
	}
	if compact {
		b.Tooltip(item.name)
	}
	b.Children(func() {
		f.icon(item.icon, 18, ic)
		if !compact {
			f.text(item.name, 14, weight, col).Grow(1)
			count := 0
			if i == 2 {
				count = len(f.s.Profiles)
			}
			if i == 3 {
				count = len(f.s.Connections)
			}
			if count > 0 {
				f.text(strconv.Itoa(count), 12, 500, p.muted)
			}
		}
	}).OnClick(func() { f.Navigate(i) })
}

func (a *App) open(name string) {
	a.modal = name
	a.opened = true
	a.query = ""
	a.cursor = 0
	if name == "import" && !a.importing {
		a.importRev = a.Backend.View().Revision
	}
	if name == "notifications" {
		a.unread = false
	}
	if name == "port" {
		a.port = strconv.Itoa(a.Backend.View().Port)
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}
func (a *App) dismiss() {
	a.opened = false
	a.modal = ""
	a.query = ""
	a.url = ""
	a.name = ""
	a.remove = ""
}
func (f *frame) busy() bool { return f.s.Busy != "" || f.s.Locked }
func (f *frame) requestSwitch(op, value string) {
	if !f.s.Online() {
		f.do(op, value)
		return
	}
	f.queued = client.Action{Op: "switch", Text: op, Value: value}
	f.open("switch")
}
func (f *frame) panelBox() ui.Element {
	return ui.Column(f.c).Shrink(0).Border(hairline, f.p.line).Background(f.p.card).Radius(13)
}
func (f *frame) sidebar(width float32) {
	p, c := f.p, f.c
	compact := width < 100
	pad := float32(13)
	if width < 190 {
		pad = 9
	}
	ui.Column(c).Width(width).Shrink(0).Padding(0, pad, 10, pad).Gap(f.density(4, 2)).Children(func() {
		ui.Row(c).Height(topBarHeight).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			if !compact {
				f.btn("收起侧栏", "", panel, "ghost", false, func() { f.collapsed = true }).Tooltip("收起侧栏  ⌘ B")
			}
		})
		brand := ui.ButtonBase(c.Key("brand")).Height(f.density(48, 42)).Gap(10).Label("myclash").Cursor(ui.CursorPointer)
		if !compact {
			brand.AlignSelf(ui.Start).Padding(0, 6).Justify(ui.Start)
		}
		brand.Children(func() {
			ui.Box(c).Size(34, 34).Draw(func(g *ui.Painter, r ui.Rect) { plane(g, r.X, r.Y, r.W, false) })
			if !compact {
				f.text("myclash", 21, 600, p.ink)
			}
		}).OnClick(func() { f.Navigate(0) })
		for i := range 5 {
			if i == 0 || i == 3 {
				title, h := "工作台", f.density(36, 30)
				if i == 3 {
					title, h = "网络监控", f.density(47, 39)
				}
				if f.h < 670 || compact {
					h -= f.density(16, 10)
				}
				ui.Row(c).Height(h).AlignItems(ui.End).Padding(0, 12, 6, 12).Children(func() {
					if !compact {
						f.text(title, 12, 500, p.muted)
					}
				})
			}
			f.nav(i, compact)
		}
		ui.Spacer(c)
		f.sidebarFooter(width, compact)
	})
}

func (f *frame) sidebarFooter(width float32, compact bool) {
	p, c, s := f.p, f.c, f.s
	status, dotCol, statusCol := "未连接", p.muted, p.sub
	switch {
	case s.Busy == "正在连接" || s.Busy == "正在切换并重新连接" || s.Busy == client.WaitingForTunnel:
		status, dotCol, statusCol = "连接中…", p.blue, p.ink
	case s.Busy == "正在断开":
		status, dotCol, statusCol = "断开中…", p.amber, p.ink
	case s.Online():
		statusCol = p.ink
		switch {
		case s.Mode == "direct":
			status, dotCol = "直连模式", p.blue
		case s.Scope == "tun":
			status, dotCol = "已连接 · TUN", p.green
			if width < 210 && s.FontSize > 15 {
				status = "已连接"
			}
		case s.Scope == "system":
			status, dotCol = "已连接 · 系统代理", p.green
			if width < 210 {
				status = "已连接 · 系统"
			}
			if width < 210 && s.FontSize > 15 {
				status = "已连接"
			}
		default:
			status, dotCol = "已连接 · 本地", p.green
			if width < 210 && s.FontSize > 15 {
				status = "已连接"
			}
		}
	}
	addr := "127.0.0.1:—"
	if s.Port > 0 {
		addr = "127.0.0.1:" + strconv.Itoa(s.Port)
	}

	if compact {
		ui.Box(c).AlignSelf(ui.Center).Size(38, 38).Children(func() {
			b := ui.ButtonBase(c.Key("nav5")).Size(38, 38).Radius(9).Center().Label("系统设置").Cursor(ui.CursorPointer).
				Tooltip(status + " · " + addr + "  (系统设置 ⌘ ,)")
			icCol := p.sub
			if b.Hovered() {
				b.Background(p.active.Alpha(.56))
				icCol = p.ink
			}
			b.Children(func() { f.icon(gear, 18, icCol) }).OnClick(func() { f.Navigate(settingsPage) })
			ui.Box(c).Absolute().Right(5).Top(5).Size(7, 7).Radius(4).Border(1.5, p.shell).Background(dotCol)
		})
		return
	}

	innerPad, leftPad, gap, btnSize := float32(6), float32(6), float32(6), float32(32)
	if width < 210 {
		innerPad, leftPad, gap, btnSize = 4, 4, 4, 30
	}
	extraH := float32(max(0, s.FontSize-client.DefaultFontSize)) * 1.5
	footerH := f.density(52, 46) + extraH
	infoH := f.density(44, 38) + extraH
	sidePad := float32(13)
	if width < 190 {
		sidePad = 9
	}
	availTextW := max(88, width-2*sidePad-leftPad-2*innerPad-gap-btnSize-2)
	addrSize := min(f.typeSize(11.5), availTextW/max(9.6, float32(len(addr))*.68))

	ui.Row(c.Key("sidebar-footer")).Height(footerH).Shrink(0).AlignItems(ui.Center).Padding(0, 2, 0, leftPad).Gap(gap).Children(func() {
		info := ui.ButtonBase(c.Key("footer-port")).Grow(1).MinWidth(0).Height(infoH).Padding(0, innerPad).Radius(8).
			Column().AlignItems(ui.Start).Justify(ui.Center).Gap(f.density(3, 2)).Label("本机代理地址 " + addr).Disabled(s.Port <= 0)
		if s.Port > 0 {
			info.Cursor(ui.CursorPointer).Tooltip(status + " · 点击复制 " + addr)
			if info.Hovered() {
				info.Background(p.active.Alpha(.56))
			}
		}
		info.Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
				dot := ui.Box(c).Size(7, 7).Shrink(0).Radius(4).Background(dotCol)
				if s.Online() {
					dot.Shadow(0, 0, 0, 3, dotCol.Alpha(.18))
				}
				f.text(status, 12.5, 600, statusCol).MinWidth(0)
			})
			ui.Text(c, addr).Font("monospace").FontSize(addrSize).TextColor(p.muted).SingleLine()
		}).OnClick(func() {
			if s.Port > 0 {
				mygo.Clipboard.WriteText(addr)
				f.feedback("已复制本机代理地址")
			}
		})
		setBtn := ui.ButtonBase(c.Key("nav5")).Size(btnSize, btnSize).Shrink(0).Radius(8).Center().Label("系统设置").
			Tooltip("系统设置  ⌘ ,").Cursor(ui.CursorPointer)
		gearCol := p.sub
		if setBtn.Hovered() {
			setBtn.Background(p.active.Alpha(.56))
			gearCol = p.ink
		}
		setBtn.Children(func() { f.icon(gear, 17.5, gearCol) }).OnClick(func() { f.Navigate(settingsPage) })
	})
}

func (f *frame) header(compact bool) {
	c, p := f.c, f.p
	left, rightPad := f.pad, f.pad
	searchBg := p.field
	if f.s.FloatingCanvas {
		left, rightPad = 12, 8
		if !p.dark {
			searchBg = p.sheet.Alpha(.78)
		}
	}
	if compact && runtime.GOOS == "darwin" {
		left = max(left, 22)
	}
	ui.Row(c).Height(topBarHeight).Shrink(0).AlignItems(ui.Center).Padding(0, rightPad, 0, left).Gap(10).Children(func() {
		if compact {
			f.btn("展开侧栏", "", panel, "ghost", false, func() { f.collapsed = false }).Tooltip("展开侧栏  ⌘ B")
		}
		f.text(pages[f.Page].name, 20, 600, p.ink)
		ui.Spacer(c)
		if f.s.Active != "" {
			f.btn("scenes", "场景", sceneIcon, "link", f.busy(), f.openScenes).Tooltip("场景模式")
		}
		b := ui.ButtonBase(c.Key("command")).Size(224, 31).Padding(0, 8, 0, 10).Gap(7).Label("搜索节点或指令").Cursor(ui.CursorPointer).Radius(8).Background(searchBg)
		edge := p.line
		if b.Hovered() {
			edge = p.blue.Alpha(.72)
		}
		b.Border(hairline, edge).Children(func() {
			f.icon(searchIcon, 15, p.muted)
			f.text("搜索节点或指令", 12.5, 400, p.muted).Grow(1)
			ui.Box(c).Radius(4).Background(p.sheet).Border(hairline, p.border).Padding(1, 5).Children(func() { f.text("⌘ K", 11, 500, p.sub) })
		}).OnClick(func() { f.open("cmd") })
		theme, ic, tip := "dark", moon, "切换深色"
		if p.dark {
			theme, ic, tip = "light", sun, "切换浅色"
		}
		f.btn(tip, "", ic, "ghost", f.busy(), func() { f.do("theme", theme) }).Tooltip(tip)
		ui.Box(c).Size(30, 32).Children(func() {
			f.btn("通知", "", bell, "ghost", false, func() { f.open("notifications") }).Tooltip("通知")
			if f.unread {
				ui.Box(c).Absolute().Right(4).Top(5).Size(8, 8).Radius(4).Border(1, p.sheet).Background(p.red)
			}
		})
	})
}

func makeFrame(c *ui.Context, a *App) *frame {
	s := a.Backend.View()
	s.FontSize = client.ClampFontSize(s.FontSize)
	dark := s.Theme == "dark" || s.Theme != "light" && c.Theme().Dark
	th := ui.LightTheme()
	if dark {
		th = ui.DarkTheme()
	}
	p := colors(dark)
	th.Font = fontStack(s.UIFont)
	th.Text = p.ink
	th.TextMuted = p.muted
	th.Background = p.shell
	th.Surface = p.card
	th.Border = p.border
	th.Accent = p.blue
	// Select and Combobox own their popup scroll views. Keep the invisible
	// track within the popup border so it won't intercept option clicks.
	th.Scrollbar = ui.Transparent
	th.ScrollbarStyle.TrackWidth = hairline
	th.FontSize = float32(s.FontSize)
	c.SetTheme(th)
	w, h := c.Size()
	return &frame{App: a, c: c, p: p, s: s, w: w, h: h, pad: 22, gap: 16}
}

func (a *App) View(c *ui.Context) {
	f := makeFrame(c, a)
	s := f.s
	if s.Active != a.lastProfile {
		a.group = ""
		a.pageNum = 0
		a.lastProfile = s.Active
		a.available = false
		if a.opened && (a.modal == "pool" || a.modal == "pool-nodes" || a.modal == "route" || a.modal == "override" || a.modal == "undo" || a.modal == "connection") {
			a.dismiss()
		}
		a.onlyFav = false
	}
	if !s.Online() || a.Page != 3 {
		a.frozen = nil
		a.paused = false
		a.closed = false
		if a.modal == "connection" {
			a.dismiss()
		}
	}
	if s.Notice != a.lastNotice {
		a.lastNotice = s.Notice
		if strings.HasPrefix(s.Notice, "测速完成") || strings.HasPrefix(s.Notice, "已更新") || strings.HasPrefix(s.Notice, "已恢复") || strings.HasPrefix(s.Notice, "已导入") ||
			strings.HasPrefix(s.Notice, "已保存场景") || strings.HasPrefix(s.Notice, "已应用场景") || s.Notice == "已删除场景" {
			a.feedback(s.Notice)
		}
	}
	if a.lastProblem != s.Problem {
		a.lastProblem = s.Problem
		if s.Problem != "" && a.modal != "notifications" {
			a.unread = true
		}
	}
	if a.importing && a.importRev != s.Revision && s.Busy == "" {
		a.importing = false
		if s.Problem == "" && strings.HasPrefix(s.Notice, "已导入") {
			a.dismiss()
			if !s.Online() {
				a.Navigate(0)
			} else {
				a.Navigate(2)
			}
		}
	}
	a.syncPreferences(s)
	f.fontShortcuts()
	c.OnWindowShortcut(ui.Cmd, ui.KeyComma, func() { a.Navigate(settingsPage) })
	c.OnWindowShortcut(ui.Cmd, ui.KeyB, func() {
		if a.Page == settingsPage {
			a.prefs.collapsed = !a.prefs.collapsed
		} else {
			a.collapsed = !a.collapsed
		}
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyK, func() { a.open("cmd") })
	c.OnWindowShortcut(ui.Cmd, ui.KeyI, func() { a.open("import") })
	c.OnWindowShortcut(ui.Cmd, ui.KeyEnter, a.Toggle)
	c.OnWindowShortcut(0, ui.KeyEscape, func() {
		if a.opened {
			return
		}
		if a.Page == settingsPage {
			if a.prefs.search != "" && !a.prefs.collapsed {
				a.prefs.search = ""
			} else {
				a.backToWorkspace()
			}
			return
		}
		a.remove = ""
		a.dismissed = s.Problem
		a.message = ""
	})
	f.shell()
	f.banner()
	f.dialogs()
}

func (f *frame) shell() ui.Element {
	side := float32(224)
	if f.w < 1060 {
		side = 196
		f.pad = 18
		f.gap = 13
	}
	if f.w < 965 {
		side = 177
		f.pad = 15
		f.gap = 12
	}
	if f.h < 702 {
		f.gap = 12
	}
	if f.h < 660 {
		f.gap = 10
	}
	settings := f.Page == settingsPage
	var gutter, rim float32
	topPad := float32(6)
	if f.s.FloatingCanvas {
		gutter, rim = cardInset, 2*hairline
		topPad = 16
		if f.h < 660 {
			topPad = 12
		}
	}
	focusSearch := settings && f.c.Shortcut(ui.Cmd, ui.KeyF)
	if settings {
		if focusSearch {
			f.prefs.collapsed = false
		}
		side = 224
		if f.w < 965 {
			side = 196
		}
		if f.prefs.collapsed {
			side = gutter
		}
		f.pad = min(32, max(22, (f.w-side)*.032))
	} else if f.collapsed {
		side = 68
	}
	if f.s.CompactDensity {
		f.pad = max(12, f.pad-5)
		f.gap = max(8, f.gap-5)
		topPad = max(4, topPad-4)
	}
	f.w -= side + gutter + 2*f.pad + rim
	f.bodyH = f.h - topBarHeight - gutter - rim - topPad - f.pad

	c, p := f.c, f.p
	// MyGo gives interactive children priority. Use the shell as the fallback
	// drag handle so padding and the collapsed title bar also move the window.
	return ui.Row(c).Fill().DragWindow().AlignItems(ui.Stretch).Background(p.shell).Children(func() {
		if settings {
			f.settingsSidebar(side, focusSearch)
		} else {
			f.sidebar(side)
		}
		// Keep the header and scroll view mounted when the layout changes.
		// Only the surface carrying the background and border moves.
		stage := ui.Column(c).Grow(1).MinWidth(0).Padding(0, gutter, gutter, 0)
		if !f.s.FloatingCanvas {
			stage.Background(p.sheet)
			if side > 0 {
				stage.Radius(12, 0, 0, 12).BorderWidth(0, 0, 0, hairline).BorderColor(p.border).Clip()
			}
		}
		stage.Children(func() {
			if settings {
				f.settingsHeader()
			} else {
				f.header(f.collapsed)
			}
			body := ui.Column(c).Grow(1).MinHeight(0).Clip()
			if f.s.FloatingCanvas {
				body.Background(p.sheet).Radius(cardRadius).Border(hairline, p.border)
			}
			body.Children(func() {
				if settings {
					f.settingsBody(topPad)
					return
				}
				ui.Scroll(c.Key("body-"+strconv.Itoa(f.Page))).Grow(1).MinHeight(0).Scrollbars(false).Padding(topPad, f.pad, f.pad, f.pad).Gap(f.gap).Children(func() {
					switch f.Page {
					case 0:
						f.home()
					case 1:
						f.proxies()
					case 2:
						f.profiles()
					case 3:
						f.connections()
					case 4:
						f.logs()
					}
				})
			})
		})
	})
}

func (f *frame) banner() {
	s, p, c := f.s, f.p, f.c
	if f.opened {
		return
	}
	msg, col := s.Problem, p.red
	if msg == f.dismissed && !s.Locked {
		msg = ""
	}
	if s.Busy != "" {
		msg = s.Busy + "…"
		col = p.blue
	} else if msg == "" && f.message != "" && time.Now().Before(f.until) {
		msg = f.message
		col = p.blue
		c.After(time.Until(f.until))
	}
	if msg == "" {
		return
	}
	ui.Overlay(c, func() {
		ui.Row(c).Absolute().Bottom(25).LeftPercent(50).TranslatePercent(-50, 0).MaxWidth(f.w).Radius(11).Background(p.sheet).Border(hairline, p.border).Shadow(0, 4, 18, 0, ui.RGBA(0, 0, 0, .16)).AlignItems(ui.Center).Padding(5, 12).Gap(8).Children(func() {
			f.icon(infoIcon, 16, col)
			f.text(msg, 13, 500, col).MinWidth(0).Tooltip(msg)
			if s.Busy != "" {
				if strings.Contains(s.Busy, "校验") || s.Busy == "正在连接" || s.Busy == client.WaitingForTunnel || strings.HasPrefix(s.Busy, "正在更新订阅") || strings.HasPrefix(s.Busy, "正在测速") {
					f.btn("abort", "取消", nil, "ghost", false, func() { f.do("abort", "") })
				}
			} else if !s.Locked {
				f.btn("关闭提示", "", closeIcon, "ghost", false, func() { f.dismissed = s.Problem; f.message = "" })
			}
		})
	})
}
