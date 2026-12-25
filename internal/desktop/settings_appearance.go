package desktop

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// Fit the font controls in the default window. Keep the page scrollable
// for smaller windows and larger type.
func (f *frame) shortAppearance() bool {
	return f.prefs.tab == appearanceTab && f.h < 900
}

func (f *frame) appearanceSettings() {
	c, p, s := f.c, f.p, f.s
	previewH := min(130, max(92, f.w*.137))
	if f.shortAppearance() {
		previewH = 72
	}
	ui.Column(c).Gap(f.density(10, 7)).Shrink(0).Children(func() {
		f.text("外观模式", 15, 600, p.ink)
		ui.Row(c).Gap(14).Children(func() {
			for _, opt := range themes {
				selected := opt.key == s.Theme
				b := ui.ButtonBase(c.Key("theme-"+opt.key)).Column().Grow(1).MinWidth(0).Basis(0).Gap(10).Padding(7, 7, 11, 7).Radius(12).Label(opt.label).Cursor(ui.CursorPointer).Disabled(f.busy())
				f.cardStyle(b, selected)
				b.Children(func() {
					ui.Box(c).FillWidth().Height(previewH).Draw(func(g *ui.Painter, r ui.Rect) {
						g.Clip(r, 7, func() { themePicture(g, r, opt.key) })
					})
					ui.Row(c).FillWidth().Padding(0, 6).Gap(6).AlignItems(ui.Center).Children(func() {
						col := p.ink
						if selected {
							col = p.blue
						}
						f.text(opt.label, 13, 500, col)
						ui.Spacer(c)
						if selected {
							f.mark()
						}
					})
				}).OnClick(func() {
					if !selected {
						f.do("theme", opt.key)
					}
				})
			}
		})
	})

	f.settingGroup("布局与显示", func() {
		f.settingSwitch("floatingCanvas", "悬浮卡片布局", "将顶栏移到内容卡片上方，在卡片右侧和底部留出间距。", s.FloatingCanvas)
		f.line()
		density := "comfortable"
		if s.CompactDensity {
			density = "compact"
		}
		f.settingRow("界面密度", "紧凑模式缩小间距，每屏可显示更多节点和连接。", func() {
			f.segments("density", []option{{"comfortable", "舒适"}, {"compact", "紧凑"}}, density, 68, f.busy())
		})
		f.line()
		side := "full"
		if s.CompactSidebar {
			side = "compact"
		}
		f.settingRow("默认侧栏", "启动时使用此布局，可在工作台临时切换。", func() {
			f.segments("sidebar", []option{{"full", "图标和文字"}, {"compact", "仅图标"}}, side, max(86, 5*f.typeSize(12.5)+18), f.busy())
		})
		f.line()
		chartRange := "short"
		if s.LongChart {
			chartRange = "long"
		}
		f.settingRow("流量图默认范围", "设置连接概览中实时流量图的时间跨度。", func() {
			f.segments("chartRange", []option{{"short", "60 秒"}, {"long", "5 分钟"}}, chartRange, 68, f.busy())
		})
		f.line()
		hint := "关闭连接地图上的线路动画。"
		if c.Preferences().ReduceMotion {
			hint = "系统已开启减少动态效果，地图动画已暂停。"
		}
		f.settingSwitch("reduceMotion", "减少动态效果", hint, s.ReduceMotion)
	})
	f.typographySettings()
}

// Draw the same miniature workspace in both themes so the automatic
// preview can use an aligned split, including the map and sidebar.
func themePicture(g *ui.Painter, r ui.Rect, theme string) {
	a, b := ui.Hex("#D1E5FF"), ui.Hex("#6F9CEC")
	if theme == "dark" {
		a, b = ui.Hex("#4D6B9B"), ui.Hex("#152857")
	}
	if theme == "auto" {
		b = ui.Hex("#314D87")
	}
	g.FillGradient(r, ui.LinearGradient{From: a, To: b, Angle: 145}, 7)
	w := r.W * .82
	box := ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + r.H*.17, W: w, H: r.H}
	g.Shadow(box, 8, 0, 0, 13, 0, ui.RGBA(10, 32, 67, .22))
	draw := func(dark bool) {
		p := colors(dark)
		g.Fill(box, p.shell, 8)
		for i, col := range []string{"#FF605B", "#FEBF3E", "#31C64E"} {
			dot(g, box.X+10+7*float32(i), box.Y+10, 4.4, ui.Hex(col))
		}
		side := w * .255
		for i := range 3 {
			y := box.Y + 23 + 14*float32(i)
			col := p.muted.Alpha(.26)
			if i == 0 {
				col = p.blue.Alpha(.7)
				g.Fill(ui.Rect{X: box.X + 5, Y: y, W: side - 10, H: 11}, p.active, 3)
			}
			dot(g, box.X+11, y+5.5, 3.5, col)
			g.Fill(ui.Rect{X: box.X + 16, Y: y + 4, W: side - 26, H: 3}, col, 1.5)
		}
		x := box.X + side
		g.Fill(ui.Rect{X: x, Y: box.Y + 4, W: w - side - 4, H: r.H}, p.sheet, 6)
		x += 8
		bodyW := w - side - 20
		g.Fill(ui.Rect{X: x, Y: box.Y + 12, W: bodyW * .32, H: 4}, p.sub.Alpha(.7), 2)
		g.Fill(ui.Rect{X: x, Y: box.Y + 23, W: bodyW, H: r.H * .32}, p.sky, 4)
		cy := box.Y + 23 + r.H*.16
		dot(g, x+bodyW*.15, cy, r.H*.15, p.blue)
		g.Fill(ui.Rect{X: x + bodyW*.29, Y: cy - 2, W: bodyW * .27, H: 4}, p.blue.Alpha(.35), 2)
		plane(g, x+bodyW*.72, cy-r.H*.09, r.H*.18, false)
		g.Fill(ui.Rect{X: x, Y: box.Y + 29 + r.H*.32, W: bodyW, H: 14}, p.field, 4)
	}
	draw(theme == "dark")
	if theme == "auto" {
		g.Clip(ui.Rect{X: r.X + r.W/2, Y: r.Y, W: r.W / 2, H: r.H}, 0, func() { draw(true) })
	}
}

func (f *frame) shortcutSettings() {
	mod := "⌘"
	if runtime.GOOS != "darwin" {
		mod = "Ctrl"
	}
	group := func(title string, items [][3]string) {
		f.settingGroup(title, func() {
			for i, item := range items {
				if i > 0 {
					f.line()
				}
				ui.Row(f.c).Height(f.density(52, 44)).AlignItems(ui.Center).Gap(5).Children(func() {
					f.text(item[0], 13.5, 500, f.p.ink)
					ui.Spacer(f.c)
					for _, key := range item[1:] {
						if key != "" {
							ui.Box(f.c).MinWidth(26).Height(24).Padding(0, 7).Center().Radius(6).Background(f.p.field).Border(hairline, f.p.border).Children(func() {
								f.text(key, 12, 500, f.p.sub)
							})
						}
					}
				})
			}
		})
	}
	group("常用操作", [][3]string{
		{"搜索节点或指令", mod, "K"}, {"导入订阅", mod, "I"}, {"连接或断开", mod, "Enter"},
	})
	group("窗口与导航", [][3]string{
		{"打开设置", mod, ","}, {"展开或收起侧栏", mod, "B"}, {"在设置中搜索", mod, "F"}, {"关闭弹窗、清空搜索或返回工作台", "", "Esc"},
	})
	group("字体与排版", [][3]string{
		{"增大字号", mod, "+"}, {"减小字号", mod, "−"}, {"还原默认字号", mod, "0"},
	})
}
