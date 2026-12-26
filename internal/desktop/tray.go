package desktop

import (
	"fmt"
	"runtime"
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
	"myclash/internal/network"
)

const (
	trayWidth  = 336
	trayHeight = 480
)

// ThemeSource maps persisted user theme settings ("auto", "light", "dark")
// to MyGo's native OS window/menu appearance source.
func ThemeSource(theme string) mygo.ThemeSource {
	switch theme {
	case "light":
		return mygo.ThemeLight
	case "dark":
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

type trayStyle struct {
	shellBg, shellRim          ui.Color
	cardBg, cardBorder         ui.Color
	heroFrom, heroTo, heroEdge ui.Color
	trackBg, thumbBg, thumbRim ui.Color
	thumbInk, hoverBg, badgeBg ui.Color
	cardShadow                 ui.Color
}

func makeTrayStyle(p palette) trayStyle {
	h := ui.Hex
	if p.dark {
		return trayStyle{
			shellBg:    h("#1B2029"),
			shellRim:   h("#343D4E"),
			cardBg:     h("#242A35"),
			cardBorder: h("#323B4B"),
			heroFrom:   h("#20324B"),
			heroTo:     h("#242A35"),
			heroEdge:   p.blue.Alpha(.34),
			trackBg:    h("#191E27"),
			thumbBg:    h("#323D50"),
			thumbRim:   h("#485770"),
			thumbInk:   h("#82BCFF"),
			hoverBg:    h("#2C3648"),
			badgeBg:    h("#2D3544"),
			cardShadow: ui.RGBA(0, 0, 0, .22),
		}
	}
	return trayStyle{
		shellBg:    h("#F3F6FB"),
		shellRim:   h("#D5DFEE"),
		cardBg:     h("#FFFFFF"),
		cardBorder: h("#E2E8F2"),
		heroFrom:   h("#ECF5FF"),
		heroTo:     h("#FFFFFF"),
		heroEdge:   p.blue.Alpha(.22),
		trackBg:    h("#EDF2F8"),
		thumbBg:    h("#FFFFFF"),
		thumbRim:   h("#D6E0EE"),
		thumbInk:   p.blue,
		hoverBg:    h("#EBF3FF"),
		badgeBg:    h("#EEF3FA"),
		cardShadow: ui.RGBA(15, 28, 52, .045),
	}
}

// NewTrayPanel creates the native, non-activating macOS menu-bar window.
// Both views submit actions to the same service on MyGo's UI thread.
func (a *App) NewTrayPanel(tray *mygo.Tray, show func(int)) *mygo.Window {
	var w *mygo.Window
	reveal := func(page int) { w.Hide(); show(page) }
	w = mygo.NewWindow(mygo.WindowOptions{
		Title: "myclash 快捷面板", Width: trayWidth, Height: trayHeight, Panel: true, Hidden: true, Frameless: true,
		DisableResize: true, CornerRadius: 16, Transparent: true,
		Content: ui.View(func(c *ui.Context) {
			c.OnWindowShortcut(0, ui.KeyEscape, func() { w.Hide() })
			a.quickView(c, reveal, mygo.App.Quit)
		}),
	})
	w.OnBlur(func() { w.Hide() })
	a.TrayPanel = func() {
		if w.IsVisible() {
			w.Hide()
			return
		}
		icon := tray.Bounds()
		screen := mygo.Screen.DisplayMatching(icon).WorkArea
		x := icon.X + (icon.Width-trayWidth)/2
		y := icon.Y + icon.Height
		if icon.Width == 0 {
			x = screen.X + screen.Width - trayWidth
			y = screen.Y
		}
		w.SetPosition(max(screen.X+6, min(x, screen.X+screen.Width-trayWidth-6)), max(screen.Y, y)+5)
		w.Show()
		w.Focus()
		w.Invalidate()
	}
	tray.OnClick(a.TrayPanel)
	tray.OnRightClick(a.TrayPanel)
	return w
}

func (a *App) quickView(c *ui.Context, show func(int), quit func()) {
	f := makeFrame(c, a)
	s, p := f.s, f.p
	ts := makeTrayStyle(p)
	th := *c.Theme()
	th.Background = ui.Transparent
	c.SetTheme(&th)

	// Clamp popover typography gently so fixed-height popover never overflows at 18px zoom.
	scale := min(float32(1.06), max(float32(0.92), float32(s.FontSize)/float32(client.DefaultFontSize)))
	tText := func(str string, size float32, weight int, col ui.Color) ui.Element {
		return ui.Text(c, str).Lang("zh-Hans").FontSize(max(10, size*scale)).FontWeight(weight).TextColor(col).SingleLine()
	}

	iconAction := func(id, tip string, ic *ui.SVG, fn func()) {
		b := ui.ButtonBase(c.Key(id)).Size(28, 28).Radius(8).Center().Label(tip).Tooltip(tip).Cursor(ui.CursorPointer)
		fg := p.sub
		if b.Hovered() {
			b.Background(ts.hoverBg)
			fg = p.ink
		}
		if b.Pressed() {
			b.Background(ts.badgeBg)
		}
		b.Children(func() { f.icon(ic, 15.5, fg) }).OnClick(fn)
	}

	trayCard := func(key string) ui.Element {
		return ui.Column(c.Key(key)).Shrink(0).Radius(12).Background(ts.cardBg).Border(hairline, ts.cardBorder).Shadow(0, 1, 3, 0, ts.cardShadow)
	}

	traySegments := func(op string, opts []option, val string, disabledFn func(string) bool, onPick func(string)) {
		ui.Row(c.Key("tray-seg-" + op)).Grow(1).Height(28).Padding(2.5).Gap(2).Radius(8).Background(ts.trackBg).Children(func() {
			for _, o := range opts {
				dis := f.busy() || (disabledFn != nil && disabledFn(o.key))
				selected := val == o.key
				b := ui.ButtonBase(c.Key("tray-" + op + "-" + o.key)).Grow(1).Basis(0).Height(23).Radius(6).Center().Label(o.label).Cursor(ui.CursorPointer).Disabled(dis)
				col, weight := p.sub, 500
				if selected {
					b.Background(ts.thumbBg).Border(hairline, ts.thumbRim).Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, .14))
					col, weight = ts.thumbInk, 600
				} else if !dis && b.Hovered() {
					b.Background(ts.thumbBg.Alpha(.45))
					col = p.ink
				}
				key := o.key
				b.Children(func() { tText(o.label, 12, weight, col) }).OnClick(func() {
					if !selected {
						onPick(key)
					}
				})
			}
		})
	}

	trayLatency := func(n client.Node) {
		col, txt := p.muted, "未测速"
		if n.Delay < 0 {
			col, txt = p.red, "超时"
		} else if n.Delay > 0 {
			txt = strconv.Itoa(n.Delay) + " ms"
			col = p.green
			if n.Delay > 120 {
				col = p.amber
			}
			if n.Delay > 350 {
				col = p.red
			}
			ui.Row(c).AlignItems(ui.End).Gap(1.5).Children(func() {
				for i := range 3 {
					bar := col
					if (i == 2 && n.Delay > 120) || (i == 1 && n.Delay > 350) {
						bar = col.Alpha(.3)
					}
					ui.Box(c).Size(2.5, float32(4+2.5*float32(i))).Radius(1).Background(bar)
				}
			})
		}
		tText(txt, 11.5, 500, col).Shrink(0)
	}

	ui.Column(c).Fill().DragWindow().Radius(16).Background(ts.shellBg).Border(2*hairline, ts.shellRim).Clip().Padding(11, 13, 12, 13).Gap(9).Children(func() {
		// 1. Header Bar: Brand + Live Pill + Quick Theme Switcher + Open Window
		ui.Row(c).Height(28).AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Box(c).Size(23, 23).Shrink(0).Draw(func(g *ui.Painter, r ui.Rect) { plane(g, r.X, r.Y, r.W, false) })
			tText("myclash", 15, 600, p.ink)

			pillCol, pillBg, pillTxt := p.muted, ts.badgeBg, "待命"
			if s.Busy != "" {
				pillCol, pillBg, pillTxt = p.blue, p.blue.Alpha(.14), "处理中"
			} else if s.Problem != "" {
				pillCol, pillBg, pillTxt = p.red, p.red.Alpha(.14), "异常"
			} else if s.Online() {
				pillCol, pillBg, pillTxt = p.green, p.green.Alpha(.14), "运行中"
			}
			ui.Row(c).Height(19).Radius(10).Background(pillBg).Padding(0, 7).Gap(4.5).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(5.5, 5.5).Radius(3).Background(pillCol)
				tText(pillTxt, 10.5, 600, pillCol)
			})

			ui.Spacer(c)

			nextTheme, themeIcon, themeTip := "dark", moon, "切换深色"
			if p.dark {
				nextTheme, themeIcon, themeTip = "light", sun, "切换浅色"
			}
			iconAction("quick-theme", themeTip, themeIcon, func() { f.do("theme", nextTheme) })
			iconAction("quick-window", "显示主窗口", panel, func() { show(0) })
		})

		// 2. Hero Status, Real-Time Speeds & Current Node Card
		hero := ui.Column(c.Key("tray-hero")).Shrink(0).Radius(13).Padding(11, 12, 9, 12).Gap(8).Shadow(0, 1, 4, 0, ts.cardShadow)
		if s.Online() {
			hero.Gradient(ts.heroFrom, ts.heroTo, 135).Border(hairline, ts.heroEdge)
		} else {
			hero.Background(ts.cardBg).Border(hairline, ts.cardBorder)
		}
		hero.Children(func() {
			// Status & Master Toggle
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				scopeIcon := globe
				if s.Scope == "tun" {
					scopeIcon = shield
				} else if s.Scope == "local" {
					scopeIcon = terminalIcon
				}
				orb := ui.Box(c).Size(34, 34).Shrink(0).Radius(10).Center()
				orbFg := p.sub
				if s.Online() {
					orb.Gradient(ui.Hex("#47ABFF"), ui.Hex("#0864EF"), 148).Shadow(0, 2, 6, 0, p.blue.Alpha(.26))
					orbFg = ui.Hex("#FFFFFF")
				} else {
					orb.Background(ts.trackBg)
				}
				orb.Children(func() { f.icon(scopeIcon, 17, orbFg) })

				ui.Column(c).Grow(1).MinWidth(0).Gap(2.5).Children(func() {
					status, statusCol := "未连接", p.ink
					if s.Online() {
						status = "已连接"
						if s.Mode == "direct" {
							status = "直连模式"
						} else if s.Scope == "local" {
							status = "本地代理"
						}
					}
					if s.Busy != "" {
						status = s.Busy
					} else if s.Problem != "" {
						status = "查看异常提示"
						statusCol = p.red
					}
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						tText(status, 14, 600, statusCol).Tooltip(s.Problem)
						if s.Online() && !s.Start.IsZero() {
							tText(elapsed(s.Start), 11, 500, p.sub)
						}
					})
					portInfo := fmt.Sprintf("%s · 127.0.0.1:%d", label(scopes, s.Scope), s.Port)
					tText(portInfo, 11.5, 400, p.muted)
				})

				f.switcher("quick-toggle", "连接开关", s.Online(), f.busy(), func() {
					if s.Active == "" {
						show(0)
					}
					a.Toggle()
				})
			})

			// Real-time Download / Upload Speed Wells
			var latest client.Sample
			if s.Online() && len(s.History) > 0 {
				latest = s.History[len(s.History)-1]
			}
			speedCol := p.muted
			if s.Online() {
				speedCol = p.ink
			}
			ui.Row(c).Gap(7).Children(func() {
				metricWell := func(ic *ui.SVG, accent ui.Color, val int64, total int64, dir string) {
					ui.Row(c).Grow(1).Basis(0).Height(31).Radius(8).Background(ts.trackBg).Padding(0, 8).Gap(6).AlignItems(ui.Center).
						Tooltip("累计" + dir + " " + bytesText(total)).Children(func() {
						ui.Box(c).Size(18, 18).Shrink(0).Radius(9).Center().Background(accent.Alpha(.14)).Children(func() {
							f.icon(ic, 11.5, accent)
						})
						tText(bytesText(val)+"/s", 12, 600, speedCol).MinWidth(0)
					})
				}
				metricWell(dnArrow, p.blue, latest.Down, s.Download, "下载")
				metricWell(upArrow, p.teal, latest.Up, s.Upload, "上传")
			})

			ui.Box(c).Height(1).Shrink(0).BorderWidth(hairline, 0, 0, 0).BorderColor(ts.cardBorder)

			// Active Node Selector Button
			grp := f.routeGroup()
			n := current(grp)
			nodeBtn := ui.ButtonBase(c.Key("quick-node")).Height(34).Radius(8).Padding(0, 6).Gap(8).AlignItems(ui.Center).Label("快速选择节点").Cursor(ui.CursorPointer)
			if nodeBtn.Hovered() {
				nodeBtn.Background(ts.hoverBg)
			}
			nodeBtn.Children(func() {
				if s.Active == "" {
					f.icon(plus, 15, p.blue)
					tText("导入第一份订阅…", 12.5, 500, p.blue).Grow(1)
				} else if s.Mode == "direct" {
					f.icon(globe, 15, p.blue)
					tText("直连模式 · 点击切回规则", 12.5, 500, p.ink).Grow(1)
				} else if n.Name == "" {
					f.icon(nodes, 15, p.sub)
					tText("选择代理节点", 12.5, 500, p.ink).Grow(1)
				} else {
					f.flag(n.Name, 20)
					tText(displayName(n.Name), 12.5, 500, p.ink).MinWidth(0).Grow(1).Tooltip(n.Name)
					ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() { trayLatency(n) })
				}
				f.icon(right, 13.5, p.muted)
			}).OnClick(func() {
				if s.Active == "" {
					show(0)
					a.open("import")
				} else if s.Mode == "direct" {
					f.do("mode", "rule")
				} else if len(s.Groups) > 0 {
					show(0)
					a.open("pick")
				} else {
					show(1)
				}
			})
		})

		// 3. Control Center Card: Routing Mode & Proxy Scope
		trayCard("tray-controls").Padding(8, 10).Gap(6).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				tText("路由", 11.5, 500, p.sub).Width(28).Shrink(0)
				traySegments("mode", modes, s.Mode, nil, func(k string) {
					f.group = ""
					f.pageNum = 0
					f.do("mode", k)
				})
			})
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				tText("范围", 11.5, 500, p.sub).Width(28).Shrink(0)
				trayOpts := []option{{"local", "本地端口"}, {"system", "系统代理"}, {"tun", "TUN"}}
				traySegments("scope", trayOpts, s.Scope, func(k string) bool {
					return runtime.GOOS != "darwin" || (k == "tun" && !network.TunnelSupported())
				}, func(k string) {
					if s.Online() {
						show(0)
					}
					f.requestSwitch("scope", k)
				})
			})
		})

		// 4. Navigation Menu & Appearance/Quit Footer Card
		trayCard("tray-menu").Padding(5).Gap(1).Children(func() {
			grp := f.routeGroup()
			prof := s.ActiveProfile()
			menuRow := func(id, title string, ic *ui.SVG, meta string, keycap bool, fn func()) {
				b := ui.ButtonBase(c.Key(id)).Height(32).Radius(8).Padding(0, 9).Gap(9).AlignItems(ui.Center).Justify(ui.Start).Label(title).Cursor(ui.CursorPointer)
				fg, icCol := p.ink, p.sub
				if b.Hovered() {
					b.Background(ts.hoverBg)
					icCol = p.blue
				}
				b.Children(func() {
					f.icon(ic, 15.5, icCol)
					tText(title, 12.5, 500, fg).Grow(1)
					if meta != "" {
						if keycap {
							ui.Box(c).Radius(5).Background(ts.badgeBg).Border(hairline, ts.cardBorder).Padding(1, 5.5).Children(func() {
								tText(meta, 10.5, 500, p.sub)
							})
						} else {
							tText(meta, 11.5, 400, p.muted).MaxWidth(118)
							f.icon(right, 13, p.muted)
						}
					} else {
						f.icon(right, 13, p.muted)
					}
				}).OnClick(fn)
			}

			connMeta := ""
			if len(s.Connections) > 0 {
				connMeta = fmt.Sprintf("%d 活动连接", len(s.Connections))
			}
			nodeMeta := grp.Name
			profMeta := prof.Name
			if profMeta == "" && len(s.Profiles) > 0 {
				profMeta = fmt.Sprintf("%d 份订阅", len(s.Profiles))
			}

			menuRow("quick-打开主窗口", "打开主窗口", overview, connMeta, false, func() { show(0) })
			menuRow("quick-代理节点", "代理节点", nodes, nodeMeta, false, func() { show(1) })
			menuRow("quick-订阅管理", "订阅管理", folders, profMeta, false, func() { show(2) })
			menuRow("quick-系统设置", "系统设置", gear, "⌘ ,", true, func() { show(settingsPage) })

			ui.Box(c).Padding(3, 6).Children(func() {
				ui.Box(c).Height(1).BorderWidth(hairline, 0, 0, 0).BorderColor(ts.cardBorder)
			})

			// Footer: 3-state Appearance Mode Cycle + Safe Danger Quit Button
			ui.Row(c).Height(29).Padding(0, 3).AlignItems(ui.Center).Children(func() {
				modeLabel, modeIc, nextCycle := "外观 · 跟随系统", appearanceIcon, "light"
				switch s.Theme {
				case "light":
					modeLabel, modeIc, nextCycle = "外观 · 浅色", sun, "dark"
				case "dark":
					modeLabel, modeIc, nextCycle = "外观 · 深色", moon, "auto"
				}
				tb := ui.ButtonBase(c.Key("quick-theme-mode")).Height(26).Radius(7).Padding(0, 8).Gap(5.5).AlignItems(ui.Center).Label(modeLabel).Tooltip("点击切换：跟随系统 / 浅色 / 深色").Cursor(ui.CursorPointer)
				tfg := p.sub
				if tb.Hovered() {
					tb.Background(ts.hoverBg)
					tfg = p.ink
				}
				tb.Children(func() {
					f.icon(modeIc, 13.5, tfg)
					tText(modeLabel, 11.5, 500, tfg)
				}).OnClick(func() { f.do("theme", nextCycle) })

				ui.Spacer(c)

				qb := ui.ButtonBase(c.Key("quick-quit")).Height(26).Radius(7).Padding(0, 9).Gap(5).AlignItems(ui.Center).Label("退出").Tooltip("退出 myclash").Cursor(ui.CursorPointer)
				qfg := p.sub
				if qb.Hovered() {
					qb.Background(p.red.Alpha(.13))
					qfg = p.red
				}
				qb.Children(func() {
					f.icon(power, 13.5, qfg)
					tText("退出", 11.5, 500, qfg)
				}).OnClick(quit)
			})
		})
	})
}
