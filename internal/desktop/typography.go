package desktop

import (
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
)

const (
	typographyKeywords = "字体与排版 界面字体 系统字体 系统默认 界面字号 字体大小 文字大小 放大 缩小 font size family typography zoom"
	systemFontLabel    = "系统默认"
)

var minus = stroke("M4 12h16")

// Keep the same hierarchy as the 14 px design without resizing native
// controls, icons, or the title bar. Keep small chart labels legible.
func (f *frame) typeSize(base float32) float32 {
	return max(10, base*float32(f.s.FontSize)/client.DefaultFontSize)
}

func fontStack(name string) string {
	if name == "" {
		return "system-ui"
	}
	return name + ", system-ui"
}

func (f *frame) setFontSize(size int) {
	size = client.ClampFontSize(size)
	if !f.busy() && size != f.s.FontSize {
		f.dispatch(client.Action{Op: "fontSize", Num: size})
	}
}

func (f *frame) fontShortcuts() {
	increase := func() { f.setFontSize(f.s.FontSize + 1) }
	f.c.OnWindowShortcut(ui.Cmd, ui.KeyEqual, increase)
	f.c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyEqual, increase)
	f.c.OnWindowShortcut(ui.Cmd, ui.KeyMinus, func() { f.setFontSize(f.s.FontSize - 1) })
	f.c.OnWindowShortcut(ui.Cmd, ui.Key0, func() { f.setFontSize(client.DefaultFontSize) })
}

func fontNames() []string {
	// MyGo returns distinct, sorted families. Hide platform-internal faces.
	names := []string{systemFontLabel}
	for _, family := range ui.FontFamilies() {
		name := strings.TrimSpace(family.Name)
		if name != "" && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "@") && name != systemFontLabel {
			names = append(names, name)
		}
	}
	return names
}

func (a *App) interfaceFonts() []string {
	if a.prefs.fonts == nil {
		// The first system font enumeration can take several frames. Publish
		// the result on the window thread and reuse it across settings visits.
		if w := a.Window; w != nil {
			a.prefs.fonts = []string{systemFontLabel}
			go func() {
				names := fontNames()
				w.Update(func() { a.prefs.fonts = names })
			}()
		} else {
			a.prefs.fonts = fontNames()
		}
	}
	return a.prefs.fonts
}

func (f *frame) typographySettings() {
	c, p, s := f.c, f.p, f.s
	size := strconv.Itoa(s.FontSize) + " px"
	mod := "⌘"
	if runtime.GOOS != "darwin" {
		mod = "Ctrl"
	}
	group := f.settingGroup("字体与排版", func() {
		f.settingRow("字号", "调整界面基础字号（"+mod+"+ / "+mod+"− / "+mod+"0）。", func() {
			if s.FontSize != client.DefaultFontSize {
				f.btn("font-reset", "还原", nil, "link", f.busy(), func() { f.setFontSize(client.DefaultFontSize) }).
					Label("还原默认字号").Tooltip("还原默认字号 · 14 px")
			}
			ui.Row(c).AlignItems(ui.Center).Padding(2).Radius(8).Background(p.field).Children(func() {
				f.btn("减小字号", "", minus, "ghost", f.busy() || s.FontSize <= client.MinFontSize, func() { f.setFontSize(s.FontSize - 1) }).
					Size(32, 28).Tooltip("减小字号")
				ui.Box(c).Width(74).Center().Children(func() { f.text(size, 13, 600, p.ink) })
				f.btn("增大字号", "", plus, "ghost", f.busy() || s.FontSize >= client.MaxFontSize, func() { f.setFontSize(s.FontSize + 1) }).
					Size(32, 28).Tooltip("增大字号")
			})
		})
		f.line()
		fonts := f.interfaceFonts()
		selected := s.UIFont
		hint := "用于导航、列表和对话框。可输入字体名称查找。"
		if selected == "" {
			selected = systemFontLabel
		} else if len(fonts) > 1 && !slices.Contains(fonts, selected) {
			hint = "此设备上找不到所选字体，已临时使用系统字体。"
		}
		f.settingRow("界面字体", hint, func() {
			ui.Combobox(c.Key("ui-font"), &selected, fonts).Label("选择界面字体").Width(228).Height(34).
				Padding(0, 10).Radius(8).BorderWidth(hairline).Background(p.field).Disabled(f.busy()).OnChange(func() {
				if selected == systemFontLabel {
					selected = ""
				}
				if selected != s.UIFont && !f.busy() {
					f.do("uiFont", selected)
				}
			})
		})
		const sample = "在 myclash 中选择节点，查看最近 60 秒的实时流量。"
		if f.shortAppearance() {
			ui.Column(c).Padding(0, 0, 10, 0).Children(func() {
				ui.Row(c).Radius(8).Background(p.field).Padding(8, 14).AlignItems(ui.Center).Gap(14).Children(func() {
					f.text("预览", 12, 500, p.muted).Shrink(0)
					f.paragraph(sample, 14, p.ink).Grow(1).MinWidth(0)
				})
			})
			return
		}
		ui.Column(c).Padding(0, 0, f.density(16, 12), 0).Children(func() {
			ui.Column(c).Radius(9).Background(p.field).Padding(f.density(13, 10), 15).Gap(6).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					f.text("预览", 12, 500, p.muted)
					ui.Spacer(c)
					f.text(size, 12, 400, p.muted)
				})
				f.paragraph(sample, 14, p.ink)
			})
		})
	})
	if f.prefs.revealTypography {
		group.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter})
		f.prefs.revealTypography = false
	}
}
