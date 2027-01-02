package desktop

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
	"myclash/internal/network"
)

func bytesText(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	v := float64(n)
	u := 0
	for v >= 1024 && u < len(units)-1 {
		u++
		v /= 1024
	}
	if u == 0 || v >= 100 {
		return fmt.Sprintf("%.0f %s", v, units[u])
	}
	return fmt.Sprintf("%.1f %s", v, units[u])
}
func elapsed(start time.Time) string {
	if start.IsZero() {
		return "00:00:00"
	}
	n := int(time.Since(start).Seconds())
	return fmt.Sprintf("%02d:%02d:%02d", n/3600, n%3600/60, n%60)
}
func scopeHelp(scope string, port int) string {
	switch scope {
	case "system":
		if runtime.GOOS == "windows" {
			return "使用当前用户的 Windows 代理设置，断开时恢复原配置"
		}
		return "仅接管遵循系统代理的应用，断开时恢复原设置"
	case "tun":
		if runtime.GOOS == "windows" {
			return "通过 Wintun 虚拟网卡转发，连接时需管理员授权"
		}
		return "通过虚拟网卡转发，需要管理员授权"
	default:
		return fmt.Sprintf("应用需手动设置 HTTP 或 SOCKS5 代理 127.0.0.1:%d", port)
	}
}
func (f *frame) groupView() client.Group {
	if f.Page == 1 {
		return f.findGroup(f.group)
	}
	return f.routeGroup()
}

func (f *frame) routeGroup() client.Group {
	if f.s.Mode == "global" {
		return f.findGroup("GLOBAL")
	}
	return f.findGroup(f.group)
}

func (f *frame) findGroup(target string) client.Group {
	for _, g := range f.s.Groups {
		if g.Name == target {
			return g
		}
	}
	if len(f.s.Groups) > 0 {
		return f.s.Groups[0]
	}
	return client.Group{}
}

func current(g client.Group) client.Node {
	for _, n := range g.Nodes {
		if n.Name == g.Now {
			return n
		}
	}
	return client.Node{Name: g.Now}
}
func (f *frame) favorites(g client.Group) []client.Node {
	if len(f.s.Favorites) == 0 {
		return nil
	}
	byName := map[string]client.Node{}
	for _, n := range g.Nodes {
		byName[n.Name] = n
	}
	var rows []client.Node
	for _, name := range f.s.Favorites {
		if n, ok := byName[name]; ok {
			rows = append(rows, n)
		}
	}
	return rows
}
func (f *frame) lat(n client.Node) {
	col, text := f.p.muted, "未测速"
	if n.Delay < 0 {
		col, text = f.p.red, "超时"
	}
	if n.Delay == -2 {
		text = "失败"
	}
	if n.Delay > 0 {
		text = strconv.Itoa(n.Delay) + " ms"
		col = f.p.green
		if n.Delay > 120 {
			col = f.p.amber
		}
		if n.Delay > 350 {
			col = f.p.red
		}
		ui.Row(f.c).AlignItems(ui.End).Gap(1.5).Children(func() {
			for i := range 3 {
				bar := col
				if (i == 2 && n.Delay > 120) || (i == 1 && n.Delay > 350) {
					bar = col.Alpha(.3)
				}
				ui.Box(f.c).Size(2.5, float32(4+3*i)).Radius(1).Background(bar)
			}
		})
	}
	f.text(text, 12, 500, col).Shrink(0)
}
func (f *frame) mark() {
	ui.Box(f.c).Size(15, 15).Shrink(0).Radius(8).Center().Background(f.p.blue).Children(func() { f.icon(check, 11, ui.Hex("#FFFFFF")) })
}
func (f *frame) switcher(id, title string, on, disabled bool, fn func()) {
	b := ui.ButtonBase(f.c.Key(id)).Label(title).Cursor(ui.CursorPointer).Disabled(disabled)
	f.switchTrack(b, on, b.Hovered() && !disabled)
	b.OnClick(fn)
}

func (f *frame) switchTrack(b ui.Element, on, highlight bool) {
	track, align := f.p.muted.Alpha(.31), ui.Start
	if on {
		track, align = f.p.blue, ui.End
	}
	b.Size(36, 21).Shrink(0).Justify(align).AlignItems(ui.Center).Radius(11).Padding(2)
	if highlight {
		b.Shadow(0, 0, 0, 3, f.p.blue.Alpha(.12))
	}
	b.Background(track).Children(func() {
		ui.Box(f.c).Size(17, 17).Radius(9).Background(ui.Hex("#FFFFFF")).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, .17))
	})
}

func (f *frame) controlHeight() float32 {
	if f.h < 710 {
		return f.density(58, 52)
	}
	return f.density(69, 56)
}

func (f *frame) controls() {
	c, p, s := f.c, f.p, f.s
	gap, pad, bw := float32(15), float32(20), float32(54)
	small := f.w < 750
	if small {
		gap = 10
		pad = 14
		bw = 48
	}
	ui.Row(c).Height(f.controlHeight()).Shrink(0).Radius(13).Background(p.card).Border(hairline, p.line).Padding(0, pad).AlignItems(ui.Center).Children(func() {
		name := func(ic *ui.SVG, title string) {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				if !small || title == "路由模式" {
					f.icon(ic, 17, p.sub)
				}
				f.text(title, 13.5, 500, p.ink)
			})
			ui.Box(c).Width(gap)
		}
		name(rules, "路由模式")
		f.segments("mode", modes, s.Mode, bw, f.busy())
		for i, opt := range scopes[1:] {
			ui.Spacer(c)
			f.verticalLine(23)
			ui.Spacer(c)

			chosen := s.Scope == opt.key
			disabled := !network.ScopeSupported(opt.key)
			apply := func() {
				v := opt.key
				if chosen {
					v = "local"
				}
				f.requestSwitch("scope", v)
			}
			ui.ButtonBase(c.Key("name-" + opt.key)).Padding(0).Gap(0).Height(35).Cursor(ui.CursorPointer).Label("切换" + opt.label).Disabled(disabled || f.busy()).Children(func() {
				name([]*ui.SVG{globe, shield}[i], opt.label)
			}).OnClick(apply)
			f.switcher("scope-"+opt.key, opt.label, chosen, disabled || f.busy(), apply)
		}
	})
}
func (f *frame) hero(height float32, welcome bool) {
	p, s, c := f.p, f.s, f.c
	bg := ui.Hex("#F1F7FF")
	if p.dark {
		bg = ui.Hex("#253144")
	}
	g := f.groupView()
	n := current(g)
	dest := locate(n.Name)
	live := s.Online() && s.Mode != "direct" && n.Name != "DIRECT" && n.Name != "REJECT"
	gap, pad, diameter := float32(20), float32(33), float32(79)
	if height < 180 || f.w < 750 {
		gap, pad, diameter = 14, 21, 66
	}
	hero := ui.Column(c).Height(height).Shrink(0).Radius(13).Border(hairline, p.blue.Alpha(.085)).Clip().Gradient(bg, p.sky, 112)
	motion := !s.ReduceMotion && !c.Preferences().ReduceMotion
	hero.Draw(func(g *ui.Painter, r ui.Rect) { f.atlas(g, r, dest, welcome, live, motion) }).Justify(ui.Center).AlignItems(ui.Start).Padding(0, pad).Gap(gap).Children(func() {
		if welcome {
			ui.Column(c).Gap(7).Children(func() {
				f.text("导入第一份订阅", 25, 600, p.ink)
				f.text("在首页选择节点，随时切换线路。", 14, 400, p.sub)
			})
			ui.Column(c).AlignItems(ui.Start).Gap(8).Children(func() {
				f.btn("main-action", "导入订阅", plus, "primary", f.busy(), func() { f.open("import") }).Height(36).Padding(0, 20)
				f.text("支持 HTTPS 地址和本地 YAML 文件", 12, 400, p.muted)
			})
			return
		}
		ui.Row(c).AlignItems(ui.Center).Padding(0, 0, 0, 7).Gap(21).Children(func() {
			col, status, action := p.muted, "未连接", "立即连接"
			if s.Online() {
				col, status, action = p.green, "已连接", "断开连接"
				if s.Mode == "direct" {
					status = "直连模式"
					col = p.blue
				} else if s.Scope == "local" {
					status = "本地代理"
				}
			}
			edge, fg := p.sheet, p.blue
			if p.dark {
				edge = ui.Hex("#36567B")
			}
			b := ui.ButtonBase(c.Key("power")).Size(diameter, diameter).Label(action).Cursor(ui.CursorPointer).Disabled(f.busy()).Radius(diameter/2).Border(5, edge).Background(p.field).Center().Tooltip(action + "  ⌘ Enter")
			if s.Online() {
				b.Gradient(ui.Hex("#55B3FF"), ui.Hex("#0864EF"), 158)
				fg = ui.Hex("#FFFFFF")
			}
			halo := float32(.105)
			if b.Hovered() {
				halo = .20
			}
			b.Shadow(0, 0, 0, 9, p.blue.Alpha(halo)).Children(func() { f.icon(power, diameter*.43, fg) }).OnClick(f.Toggle)
			ui.Column(c).Gap(6).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
					f.text(status, diameter*.355, 600, p.ink)
					ui.Box(c).Size(9, 9).Radius(5).Background(col).Shadow(0, 0, 0, 4, col.Alpha(.1))
				})
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					f.icon(clockIcon, 14, p.sub)
					f.text(elapsed(s.Start), 14, 400, p.sub)
					if s.Online() {
						title := "出口检测"
						if r := s.Report; len(r.Results) > 2 && r.Results[2].OK {
							title = "上次 · " + r.Results[2].Value
						}
						f.btn("probe-link", title, nil, "link", false, func() { f.openSetting(diagnosticsTab) }).Height(21).Padding(0, 6)
					}
				})
			})
		})
		f.nodePicker(n)
	})
}
func (f *frame) nodePicker(n client.Node) {
	c, p, s := f.c, f.p, f.s
	b := ui.ButtonBase(c.Key("pick")).MaxWidth(max(255, f.w*.41)).Height(36).Radius(9).Gap(9).Padding(0, 12).Label("切换出站节点").Cursor(ui.CursorPointer).Disabled(f.busy()).Border(hairline, p.blue.Alpha(.11)).Background(p.card.Alpha(.9))
	if b.Hovered() {
		b.Border(hairline, p.blue.Alpha(.72))
	}
	b.Children(func() {
		if s.Mode == "direct" || n.Name == "" {
			hint := "选择节点"
			if !s.Online() && len(s.Groups) == 0 {
				hint = "连接后加载节点"
			}
			if s.Mode == "direct" {
				hint = "直连 · 切换规则模式"
			}
			f.icon(globe, 16, p.sub)
			f.text(hint, 13, 500, p.ink)
		} else {
			f.flag(n.Name, 21)
			f.text(displayName(n.Name), 13, 500, p.ink).MinWidth(0).Tooltip(n.Name)
			f.verticalLine(14)
			f.lat(n)
		}
		f.icon(expand, 14, p.muted)
	}).OnClick(func() {
		if s.Mode == "direct" {
			f.do("mode", "rule")
			return
		}
		if len(s.Groups) == 0 {
			f.Navigate(1)
			return
		}
		f.open("pick")
	})
}
func (f *frame) welcome() {
	c, p, s := f.c, f.p, f.s
	size := min(280, max(180, f.h*f.density(.312, .28)))
	if f.h < 660 {
		size = 155
	}
	f.hero(size, true)
	ui.Box(c).Padding(6, 0, 0, 0).Children(func() { f.text("连接偏好", 15, 600, p.ink) })
	f.controls()
	f.panelBox().Padding(13, 19, 8, 19).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Height(34).Children(func() {
			f.text("代理范围", 15, 600, p.ink)
			ui.Spacer(c)
			f.btn("settings", "更多设置", gear, "ghost", false, func() { f.openSetting(proxyTab) })
		})
		for i, opt := range scopes {
			if i > 0 {
				f.line()
			}
			disabled := !network.ScopeSupported(opt.key)
			col := p.sub
			if opt.key == s.Scope {
				col = p.blue
			}
			b := ui.ButtonBase(c.Key("pref-"+opt.key)).Height(f.density(66, 54)).Radius(6).Padding(0, 2).Gap(12).AlignItems(ui.Center).Label("选择" + opt.label).Cursor(ui.CursorPointer).Disabled(disabled || f.busy())
			if b.Hovered() {
				b.Background(p.field)
			}
			b.Children(func() {
				f.icon([]*ui.SVG{chart, globe, shield}[i], 18, col)
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					f.text(opt.label, 13, 600, col)
					hint := scopeHelp(opt.key, s.Port)
					if disabled {
						hint = "当前平台暂不支持"
					}
					f.text(hint, 12, 400, p.sub)
				})
				if opt.key == s.Scope {
					f.mark()
				}
			}).OnClick(func() { f.do("scope", opt.key) })
		}
	})
}
func (f *frame) home() {
	if f.s.Active == "" {
		f.welcome()
		return
	}
	p, c, s := f.p, f.c, f.s
	favH := f.density(130, 110)
	if f.h < 710 {
		favH = 110
	}
	if f.h < 660 {
		favH = 104
	}
	height := max(315, f.bodyH-3*f.gap-favH-f.controlHeight())
	heroH := min(320, height*f.density(.478, .41))
	if height < 345 {
		heroH = height - 175
	}
	f.hero(heroH, false)
	f.controls()
	ui.Row(c).Height(height - heroH).Gap(f.gap).AlignItems(ui.Stretch).Shrink(0).Children(func() {
		f.trafficPanel()
		f.panelBox().Width(max(218, (f.w-f.gap)*.366)).Padding(14, 17, 16, 17).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				f.text("当前订阅", 15, 600, p.ink)
				ui.Spacer(c)
				f.btn("管理订阅", "", right, "ghost", false, func() { f.Navigate(2) })
			})
			ui.Spacer(c)
			f.profileLabel(s.ActiveProfile())
			ui.Spacer(c)
			f.usage(s.ActiveProfile())
			ui.Box(c).Height(11)
			ui.Row(c).Children(func() {
				f.text("到期时间", 12, 400, p.sub)
				ui.Spacer(c)
				f.text(expiry(s.ActiveProfile()), 12, 400, p.sub)
			})
		})
	})
	f.panelBox().Height(favH).Padding((favH-95)/2, f.density(17, 13)).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			f.text("常用节点", 15, 600, p.ink)
			ui.Spacer(c)
			f.btn("all-nodes", "全部节点", right, "link", false, func() { f.onlyFav = false; f.Navigate(1) }).Height(25).Padding(0, 5)
		})
		group := f.groupView()
		stars := f.favorites(group)
		if len(stars) == 0 {
			ui.Row(c).Height(59).AlignItems(ui.Center).Gap(10).Children(func() {
				f.icon(star, 18, p.muted)
				f.text("在代理节点中标星，即可在这里快速切换。", 13, 400, p.sub)
			})
			return
		}
		ui.Row(c).Gap(f.density(12, 8)).Children(func() {
			for _, n := range stars[:min(4, len(stars))] {
				chosen := n.Name == group.Now && s.Mode != "direct"
				b := ui.ButtonBase(c.Key("fav-"+n.Name)).Height(62).Grow(1).Basis(0).MinWidth(0).Radius(10).
					Padding(0, f.density(12, 8)).Gap(f.density(10, 6)).Label(n.Name).Cursor(ui.CursorPointer).Disabled(f.busy())
				f.cardStyle(b, chosen)
				b.Children(func() {
					f.flag(n.Name, 25)
					ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
						f.text(displayName(n.Name), 13.5, 500, p.ink).Tooltip(n.Name)
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() { f.lat(n) })
					})
					if chosen {
						f.mark()
					}
				}).OnClick(func() { f.choose(group, n) })
			}
			for i := len(stars); i < 4; i++ {
				ui.Box(c).Grow(1).Basis(0)
			}
		})
	})
}
func (f *frame) cardStyle(b ui.Element, selected bool) {
	edge, bg := f.p.line, f.p.card
	if selected {
		edge = f.p.blue.Alpha(.55)
		bg = f.p.tint
	}
	if b.Hovered() {
		edge = f.p.blue.Alpha(.72)
		bg = f.p.tint
	}
	b.Border(hairline, edge).Background(bg)
}
func (f *frame) trafficPanel() {
	p, c, s := f.p, f.c, f.s
	n, text, ticks := 60, "最近 60 秒", []string{"60 秒前", "50 秒", "40 秒", "30 秒", "20 秒", "10 秒", "现在"}
	if f.longRange {
		n, text, ticks = 300, "最近 5 分钟", []string{"5 分钟前", "4 分钟", "3 分钟", "2 分钟", "1 分钟", "现在"}
	}
	h := s.History[max(0, len(s.History)-n):]
	var latest client.Sample
	if len(h) > 0 {
		latest = h[len(h)-1]
		for len(h) > 1 && latest.At.Sub(h[0].At) >= time.Duration(n)*time.Second {
			h = h[1:]
		}
	}
	pad := float32(18)
	if f.w < 750 {
		pad = 12
	}
	f.panelBox().Grow(1).MinWidth(0).Shrink(1).Padding(13, pad, 14, pad).Gap(9).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			f.text("实时流量", 15, 600, p.ink)
			ui.Spacer(c)
			f.btn("time-range", text, down, "ghost", false, func() { f.longRange = !f.longRange }).Height(30).Padding(0, 4)
		})
		ui.Row(c).Gap(20).AlignItems(ui.Center).Children(func() {
			f.speedRow("下载", latest.Down, s.Download, dnArrow, p.blue)
			f.speedRow("上传", latest.Up, s.Upload, upArrow, p.teal)
		})
		graph := ui.Box(c).Grow(1).MinHeight(38)
		x, _, over := graph.PointerPosition()
		if !over {
			x = -1
		}
		graph.Draw(func(g *ui.Painter, r ui.Rect) { f.traffic(g, r, h, n, x) })
		ui.Row(c).Children(func() {
			for i, t := range ticks {
				if i > 0 {
					ui.Spacer(c)
				}
				f.text(t, 10.5, 400, p.muted)
			}
		})
	})
}
func (f *frame) speedRow(name string, v, total int64, ic *ui.SVG, col ui.Color) {
	c, p := f.c, f.p
	num, unit, _ := strings.Cut(bytesText(v), " ")
	size := float32(21)
	if f.w < 810 {
		size = 17
	}
	ui.Row(c).AlignItems(ui.Center).Gap(5).Tooltip("累计" + name + " " + bytesText(total)).Children(func() {
		ui.Box(c).Size(20, 20).Radius(10).Center().Background(col.Alpha(.1)).Children(func() { f.icon(ic, 14, col) })
		f.text(name, 12, 400, p.sub)
		f.text(num, size, 600, p.ink)
		f.text(unit+"/s", 12, 400, p.sub)
	})
}
