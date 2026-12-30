package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
	"myclash/internal/network"
)

func TestFullPageSettings(t *testing.T) {
	_, a := startUI()
	a.Navigate(4)
	view := ui.NewTester(a.View, 900, 600)
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err, view.Texts())
		}
	}
	click("搜索")
	view.Type("保留筛选")
	view.Key(ui.Cmd, ui.KeyComma)
	if a.Page != settingsPage || view.HasText("Mihomo 快捷面板") || !view.HasText("返回工作台") {
		t.Fatal(view.Texts())
	}
	for i, tab := range settingTabs {
		click(tab.name)
		if a.prefs.tab != i {
			t.Fatalf("%v opened %d", tab.name, a.prefs.tab)
		}
	}
	click("收起设置侧栏")
	if !a.prefs.collapsed || view.HasText("返回工作台") || !view.HasText("展开设置侧栏") {
		t.Fatal(view.Texts())
	}
	view.Key(ui.Cmd, ui.KeyF)
	view.Type("socks5")
	if a.prefs.collapsed || a.prefs.search != "socks5" || !view.HasText("端口与终端") || view.HasText("通用与外观") {
		t.Fatal(a.prefs.search, view.Texts())
	}
	view.Key(0, ui.KeyEnter)
	if a.prefs.tab != portsTab || a.prefs.search != "" || !view.HasText("复制终端命令") {
		t.Fatal(view.Texts())
	}
	click("修改端口")
	view.Key(0, ui.KeyEscape)
	if a.opened || a.Page != settingsPage {
		t.Fatal("escape dismissed settings behind the dialog")
	}
	click("搜索设置")
	view.Type("no-such-tab")
	if !view.HasText("未找到相关设置") {
		t.Fatal(view.Texts())
	}
	view.Key(0, ui.KeyEscape)
	if a.prefs.search != "" || a.Page != settingsPage {
		t.Fatal("escape should clear search first")
	}
	view.Key(0, ui.KeyEscape)
	if a.Page != 4 || a.filter != "保留筛选" || a.collapsed {
		t.Fatal("lost workspace", a.Page, a.filter)
	}
	click("系统设置")
	if a.prefs.tab != portsTab || a.prefs.collapsed {
		t.Fatal("last setting was not retained")
	}
	click("关闭设置")
	if a.Page != 4 || a.filter != "保留筛选" {
		t.Fatal("lost log filter")
	}
}

func TestSettingsActions(t *testing.T) {
	s, a := startUI()
	view := ui.NewTester(a.View, 1192, 778)
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err, view.Texts())
		}
	}
	click("更多设置")
	if a.prefs.tab != proxyTab || a.Page != settingsPage {
		t.Fatal(view.Texts())
	}
	click("全局")
	if len(s.actions) != 1 || s.actions[0].Op != "mode" || s.actions[0].Value != "global" {
		t.Fatal(s.actions)
	}
	s.actions = nil
	s.Start = time.Now()
	view.Frame()
	if network.ScopeSupported("system") {
		click("本地端口")
		if a.modal != "switch" || !a.opened || len(s.actions) != 0 {
			t.Fatal("missing reconnect confirmation")
		}
		click("取消")
	}
	click("端口与终端")
	click("修改端口")
	if a.opened {
		t.Fatal("editing port while online")
	}
	s.Start = time.Time{}
	view.Frame()
	click("修改端口")
	view.Key(ui.Cmd, ui.KeyA)
	view.Type("8888")
	click("保存")
	if len(s.actions) != 1 || s.actions[0].Op != "port" || s.actions[0].Num != 8888 {
		t.Fatal(s.actions)
	}
	s.actions = nil
	s.Pending = true
	click("诊断与恢复")
	click("重试恢复系统代理")
	if len(s.actions) != 1 || s.actions[0].Op != "restore" {
		t.Fatal(s.actions)
	}
	click("返回工作台")
	view.Key(ui.Cmd, ui.KeyK)
	view.Type("混合端口")
	view.Key(0, ui.KeyEnter)
	if a.prefs.tab != portsTab || a.Page != settingsPage || a.opened {
		t.Fatal(view.Texts())
	}
}

func TestInterfaceDensity(t *testing.T) {
	s, a := startUI()
	s.Events = []string{"10:00:02     第二条记录", "10:00:01     第一条记录"}
	a.Navigate(4)
	view := ui.NewTester(a.View, 900, 600)
	rowSpacing := func() float32 {
		t.Helper()
		top, ok1 := view.Find("第二条记录")
		bottom, ok2 := view.Find("第一条记录")
		if !ok1 || !ok2 || bottom.Y <= top.Y {
			t.Fatal("log rows missing or overlapping", top, bottom)
		}
		return bottom.Y - top.Y
	}
	comfortable := rowSpacing()
	view.Key(ui.Cmd, ui.KeyK)
	view.Type("密度")
	view.Key(0, ui.KeyEnter)
	if a.Page != settingsPage || a.prefs.tab != appearanceTab || !view.HasText("界面密度") {
		t.Fatal("could not find density in settings", view.Texts())
	}
	if err := view.Click("舒适"); err != nil || len(s.actions) != 0 {
		t.Fatal("default should be selected without saving", err, s.actions)
	}
	if err := view.Click("紧凑"); err != nil || len(s.actions) != 1 || s.actions[0].Op != "density" || s.actions[0].Value != "compact" {
		t.Fatal("density action", err, s.actions)
	}
	s.CompactDensity = true
	view.Frame()
	view.Key(0, ui.KeyEscape)
	if compact := rowSpacing(); compact >= comfortable {
		t.Fatalf("log spacing did not shrink: %v -> %v", comfortable, compact)
	}
	s.CompactDensity = false
	view.Frame()
	if rowSpacing() != comfortable {
		t.Fatal("comfortable spacing did not return")
	}
}

func TestSettingsDrag(t *testing.T) {
	_, a := startUI()
	a.Navigate(settingsPage)
	hit := false
	view := ui.NewTester(func(c *ui.Context) {
		if makeFrame(c, a).shell().WindowDoubleClicked() {
			hit = true
		}
	}, 900, 600)
	for _, pos := range [][2]float32{{500, 30}, {90, 540}} {
		hit = false
		view.ClickAt(pos[0], pos[1])
		view.ClickAt(pos[0], pos[1])
		view.Frame()
		if !hit {
			t.Fatal("not a drag handle", pos)
		}
	}
}

func TestFloatingCanvasSurfaces(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		s, a := startUI()
		s.Theme = theme
		p := colors(theme == "dark")
		view := ui.NewTester(a.View, 900, 600)
		for _, floating := range []bool{true, false} {
			s.FloatingCanvas = floating
			outer := p.sheet
			if floating {
				outer = p.shell
			}
			for _, page := range []int{0, settingsPage} {
				a.Navigate(page)
				for _, collapsed := range []bool{false, true} {
					a.collapsed, a.prefs.collapsed = collapsed, collapsed
					view.Frame()
					img := view.Image()
					check := func(x, y int, want ui.Color) {
						t.Helper()
						got := img.RGBAAt(x, y)
						if got.R != want.R || got.G != want.G || got.B != want.B {
							t.Fatalf("theme=%s floating=%t page=%d collapsed=%t at (%d,%d) got %v want %v", theme, floating, page, collapsed, x, y, got, want)
						}
					}
					check(425, 14, outer)
					check(897, 220, outer)
					// Sample the bottom inset beside the scrolling content. The
					// typography section can now extend all the way to the edge.
					check(888, 597, outer)
					check(425, 52, p.sheet)
					if page == settingsPage && collapsed {
						check(2, 145, outer)
					}
				}
			}
		}
	}
}

func TestTypographySettings(t *testing.T) {
	s, a := startUI()
	a.prefs.fonts = []string{systemFontLabel, "Georgia", "Helvetica Neue"}
	view := ui.NewTester(a.View, 900, 600)
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err, view.Texts())
		}
	}
	expect := func(op, value string, num int) {
		t.Helper()
		if len(s.actions) != 1 || s.actions[0].Op != op || s.actions[0].Value != value || s.actions[0].Num != num {
			t.Fatalf("unexpected actions: %+v", s.actions)
		}
		s.actions = nil
	}
	view.Key(ui.Cmd, ui.KeyK)
	view.Type("字体")
	view.Key(0, ui.KeyEnter)
	if !view.HasText("14 px") || !view.HasText("字体与排版") {
		t.Fatal("typography search", view.Texts())
	}
	click("增大字号")
	expect("fontSize", "", 15)
	s.FontSize = 15
	view.Frame()
	click("还原默认字号")
	expect("fontSize", "", 14)
	click("减小字号")
	expect("fontSize", "", 14)
	click("选择界面字体")
	view.Key(ui.Cmd, ui.KeyA)
	view.Type("geo")
	if !view.HasText("Georgia") || view.HasText("Helvetica Neue") {
		t.Fatal("font filtering", view.Texts())
	}
	view.Key(0, ui.KeyEnter)
	expect("uiFont", "Georgia", 0)
	s.UIFont = "Georgia"
	view.Frame()
	click("选择界面字体")
	click(systemFontLabel)
	expect("uiFont", "", 0)
	s.UIFont = "Unavailable family"
	view.Frame()
	if !view.HasText("已临时使用系统字体") || len(s.actions) != 0 {
		t.Fatal("missing font should fall back without overwriting the saved choice")
	}
	s.UIFont = ""
	s.FontSize = client.MinFontSize
	view.Frame()
	view.Key(ui.Cmd, ui.KeyMinus)
	if len(s.actions) != 0 {
		t.Fatal("went below minimum size", s.actions)
	}
	view.Key(ui.Cmd|ui.Shift, ui.KeyEqual)
	expect("fontSize", "", 12)
	s.FontSize = client.MaxFontSize
	view.Frame()
	view.Key(ui.Cmd, ui.KeyEqual)
	if len(s.actions) != 0 {
		t.Fatal("went above maximum size", s.actions)
	}
	view.Key(ui.Cmd, ui.Key0)
	expect("fontSize", "", 14)
	view.Key(ui.Cmd, ui.KeyMinus)
	expect("fontSize", "", 17)
}

func TestWorkspaceTypography(t *testing.T) {
	s, a := startUI()
	view := ui.NewTester(a.View, 1192, 778)
	title := func() ui.Rect {
		r, ok := view.Find("导入第一份订阅")
		if !ok {
			t.Fatal("welcome title missing")
		}
		return r
	}
	normal := title()
	s.FontSize = client.MaxFontSize
	view.Frame()
	large := title()
	s.FontSize = client.MinFontSize
	view.Frame()
	small := title()
	if large.W <= normal.W || normal.W <= small.W {
		t.Fatalf("title width did not scale: %v %v %v", small, normal, large)
	}
}

func TestProxyScopeControls(t *testing.T) {
	for _, target := range scopes[1:] {
		t.Run(target.key, func(t *testing.T) {
			if !network.ScopeSupported(target.key) {
				t.Skip("unsupported scope")
			}
			s, a := startUI()
			s.Scope = "local"
			a.openSetting(proxyTab)
			view := ui.NewTester(a.View, 1192, 778)
			if err := view.Click(target.label); err != nil {
				t.Fatal(err)
			}
			if len(s.actions) != 1 || s.actions[0].Op != "scope" || s.actions[0].Value != target.key {
				t.Fatal(s.actions)
			}
			s.actions = nil
			s.Start = time.Now()
			view.Frame()
			if err := view.Click(target.label); err != nil {
				t.Fatal(err)
			}
			if a.modal != "switch" || !a.opened || len(s.actions) != 0 {
				t.Fatal("missing reconnect confirmation")
			}
			if err := view.Click("切换并重连"); err != nil {
				t.Fatal(err)
			}
			if len(s.actions) != 1 || s.actions[0].Op != "switch" || s.actions[0].Value != target.key || s.actions[0].Text != "scope" {
				t.Fatal(s.actions)
			}
		})
	}
}
