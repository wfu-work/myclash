package desktop

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
)

func TestTrayGlobalRouteWhileBrowsingOtherGroup(t *testing.T) {
	s, a := startUI()
	s.Active, s.Mode = "p", "global"
	s.Groups = []client.Group{
		{Name: "GLOBAL", Kind: "Selector", Now: "全局出口"},
		{Name: "浏览组", Kind: "Selector", Now: "其他节点"},
	}
	a.Page, a.group = 1, "浏览组"
	view := ui.NewTester(func(c *ui.Context) {
		a.quickView(c, func(int) {}, func() {})
	}, trayWidth, trayHeight)
	if !view.HasText("全局出口") || view.HasText("其他节点") || a.group != "浏览组" {
		t.Fatal(view.Texts())
	}
}

func TestTrayQuickViewThemesAndActions(t *testing.T) {
	s, a := startUI()
	s.Theme = "light"

	var shown int = -1
	var quitted bool
	render := func() *ui.Tester {
		return ui.NewTester(func(c *ui.Context) {
			a.quickView(c, func(page int) { shown = page }, func() { quitted = true })
		}, trayWidth, trayHeight)
	}

	// 1. Light theme surface check & toggle to dark.
	lightView := render()
	lightPx := color.NRGBAModel.Convert(lightView.Image().At(16, 16)).(color.NRGBA)
	if lightPx.R < 225 || lightPx.G < 230 || lightPx.B < 238 {
		t.Fatalf("expected light popover surface at (16,16), got %+v", lightPx)
	}
	if err := lightView.Click("切换深色"); err != nil {
		t.Fatalf("click switch to dark: %v", err)
	}
	if len(s.actions) == 0 || s.actions[len(s.actions)-1] != (client.Action{Op: "theme", Value: "dark"}) {
		t.Fatalf("expected theme=dark action, got %+v", s.actions)
	}

	// 2. Dark theme surface check & toggle back to light.
	s.Theme = "dark"
	darkView := render()
	darkPx := color.NRGBAModel.Convert(darkView.Image().At(16, 16)).(color.NRGBA)
	if darkPx.R > 48 || darkPx.G > 55 || darkPx.B > 68 {
		t.Fatalf("expected dark popover surface at (16,16), got %+v", darkPx)
	}
	if err := darkView.Click("切换浅色"); err != nil {
		t.Fatalf("click switch to light: %v", err)
	}
	if s.actions[len(s.actions)-1] != (client.Action{Op: "theme", Value: "light"}) {
		t.Fatalf("expected theme=light action, got %+v", s.actions)
	}

	// 3. Connected state telemetry, mode switch, navigation, and quit.
	s.Profiles = []client.Profile{{ID: "p1", Name: "主力订阅", Nodes: 8, Updated: time.Now()}}
	s.Active = "p1"
	s.Start = time.Now().Add(-95 * time.Second)
	s.Groups = []client.Group{{
		Name: "节点选择",
		Kind: "Selector",
		Now:  "香港 01 · IEPL",
		Nodes: []client.Node{
			{Name: "香港 01 · IEPL", Kind: "Shadowsocks", Delay: 28},
		},
	}}
	s.History = []client.Sample{{At: time.Now(), Down: 2 * 1024 * 1024, Up: 512 * 1024}}
	s.Connections = []client.Connection{{ID: "c1", Host: "example.com:443"}}

	onlineView := render()
	joined := strings.Join(onlineView.Texts(), " | ")
	for _, want := range []string{"已连接", "2.0 MB/s", "512 KB/s", "香港 01 · IEPL", "28 ms", "规则", "全局", "直连", "代理节点", "订阅管理", "系统设置"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in tray texts, got: %s", want, joined)
		}
	}

	if err := onlineView.Click("全局"); err != nil {
		t.Fatalf("click global mode: %v", err)
	}
	if !slices.Contains(s.actions, client.Action{Op: "mode", Value: "global"}) {
		t.Fatalf("expected mode=global action, got %+v", s.actions)
	}

	if err := onlineView.Click("系统设置"); err != nil {
		t.Fatalf("click settings: %v", err)
	}
	if shown != settingsPage {
		t.Fatalf("expected shown=%d, got %d", settingsPage, shown)
	}

	if err := onlineView.Click("退出"); err != nil {
		t.Fatalf("click quit: %v", err)
	}
	if !quitted {
		t.Fatalf("expected quit callback to run")
	}

	// Optional visual snapshots when MYCLASH_SHOTS is provided.
	if dir := os.Getenv("MYCLASH_SHOTS"); dir != "" {
		_ = os.MkdirAll(dir, 0755)
		save := func(name string, v *ui.Tester) {
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, v.Image()); err != nil {
				t.Fatal(err)
			}
		}
		save("tray-dark-online", onlineView)
		s.Theme = "light"
		save("tray-light-online", render())
		s.Start = time.Time{}
		s.History = nil
		s.Connections = nil
		save("tray-light-idle", render())
		s.Theme = "dark"
		save("tray-dark-idle", render())
	}
}
