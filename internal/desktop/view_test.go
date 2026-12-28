package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
	"myclash/internal/network"
)

type stub struct {
	client.Snapshot
	actions []client.Action
}

func (b *stub) View() client.Snapshot    { return b.Snapshot }
func (b *stub) Dispatch(a client.Action) { b.actions = append(b.actions, a) }
func startUI() (*stub, *App) {
	s := &stub{Snapshot: client.Snapshot{Settings: client.Settings{Theme: "auto", Scope: "system", Mode: "rule", Port: 7890, FloatingCanvas: true, FontSize: client.DefaultFontSize}}}
	return s, &App{Backend: s}
}

func TestWindowDragRegions(t *testing.T) {
	// MyGo's headless host cannot move an OS window. WindowDoubleClicked
	// follows the same hit test as a drag and identifies the handle hit.
	for _, tc := range []struct {
		name      string
		x, y      float32
		collapsed bool
	}{
		{"title", 500, 38, false},
		{"sidebar", 105, 500, false},
		{"beside logo", 200, 76, false},
		{"above title", 500, 5, false},
		{"collapsed top", 500, 24, true},
		{"collapsed sidebar", 33, 500, true},
		{"content margin", 235, 140, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, a := startUI()
			a.collapsed = tc.collapsed
			hit := false
			view := ui.NewTester(func(c *ui.Context) {
				if makeFrame(c, a).shell().WindowDoubleClicked() {
					hit = true
				}
			}, 1120, 740)
			view.ClickAt(tc.x, tc.y)
			view.ClickAt(tc.x, tc.y)
			view.Frame()
			if !hit || a.opened || len(s.actions) != 0 {
				t.Fatalf("expected only a window handle at (%v, %v)", tc.x, tc.y)
			}
		})
	}
}

func TestNavigation(t *testing.T) {
	s, a := startUI()
	view := ui.NewTester(a.View, 1192, 778)
	if e := view.Click("导入订阅"); e != nil || !a.opened || a.modal != "import" {
		t.Fatal("missing import dialog", e)
	}
	view.Key(0, ui.KeyEscape)
	if a.opened {
		t.Fatal("dialog still open")
	}
	for i, name := range []string{"订阅管理", "代理节点", "活动连接", "运行日志", "系统设置", "返回工作台", "连接概览"} {
		if e := view.Click(name); e != nil {
			t.Fatal(i, e, view.Texts())
		}
		if a.Page != []int{2, 1, 3, 4, settingsPage, 4, 0}[i] {
			t.Fatal("wrong page", name, a.Page)
		}
	}
	if err := view.Click("全局"); err != nil {
		t.Fatal(err)
	}
	if len(s.actions) != 1 || s.actions[0].Value != "global" {
		t.Fatalf("bad action %+v", s.actions)
	}
	if e := view.Click("收起侧栏"); e != nil {
		t.Fatal(e)
	}
	if !a.collapsed {
		t.Fatal("sidebar")
	}
	if e := view.Click("展开侧栏"); e != nil {
		t.Fatal(e)
	}
	if err := view.Click("搜索节点或指令"); err != nil || a.modal != "cmd" {
		t.Fatal("title bar search", err, a.modal)
	}
}
func TestScreens(t *testing.T) {
	s, a := startUI()
	dir := os.Getenv("MYCLASH_SHOTS")
	if dir != "" {
		os.MkdirAll(dir, 0755)
	}
	shot := func(name string, w, h int) {
		view := ui.NewTester(a.View, w, h)
		if dir == "" {
			return
		}
		f, e := os.Create(filepath.Join(dir, name+".png"))
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if e = png.Encode(f, view.Image()); e != nil {
			t.Fatal(e)
		}
	}
	shot("home", 1192, 778)
	shot("small", 900, 600)
	s.FontSize = client.MaxFontSize
	shot("welcome-large", 900, 600)
	a.open("import")
	shot("import-large", 900, 600)
	a.dismiss()
	s.FontSize = client.DefaultFontSize
	a.Navigate(settingsPage)
	shot("settings", 1192, 778)
	shot("typography", 1192, 954)
	shot("settings-small", 900, 600)
	s.FontSize = client.MaxFontSize
	a.openSettingMatch(appearanceTab, "字号")
	shot("type-large-small", 900, 600)
	s.FontSize = client.MinFontSize
	shot("type-min", 1192, 778)
	s.FontSize = client.DefaultFontSize
	s.CompactDensity = true
	shot("settings-compact", 1192, 778)
	shot("settings-compact-small", 900, 600)
	s.CompactDensity = false
	s.FloatingCanvas = false
	shot("settings-classic", 1192, 778)
	s.FloatingCanvas = true
	s.Theme = "dark"
	shot("settings-dark", 1192, 778)
	s.FontSize = 16
	shot("typography-dark", 1192, 1012)
	s.FontSize = client.DefaultFontSize
	a.backToWorkspace()
	shot("dark", 1192, 778)
	s.Theme = "light"
	a.open("import")
	shot("import", 1192, 778)
	a.dismiss()
	s.Profiles = []client.Profile{{ID: "a", Name: "本地回环测试", Origin: "本地文件", Nodes: 2, Updated: time.Now()}}
	s.Active = "a"
	s.Start = time.Now().Add(-128 * time.Second)
	s.Groups = []client.Group{{Name: "路线", Kind: "Selector", Now: "回环节点 A", Nodes: []client.Node{{Name: "回环节点 A", Kind: "Http", Delay: 0}, {Name: "回环节点 B", Kind: "Http", Delay: -1}}}}
	s.Version = "v1.19.36"
	s.Groups[0].Nodes = append(s.Groups[0].Nodes, client.Node{Name: "香港 01 · IEPL", Kind: "Shadowsocks", Delay: 28}, client.Node{Name: "东京 02", Kind: "Trojan", Delay: 52}, client.Node{Name: "新加坡 01", Kind: "VLESS", Delay: 67}, client.Node{Name: "洛杉矶 03", Kind: "Hysteria 2", Delay: 158})
	s.Groups[0].Now = "香港 01 · IEPL"
	s.Favorites = []string{"香港 01 · IEPL", "东京 02", "新加坡 01", "洛杉矶 03"}
	s.Profiles[0].Name = "界面测试数据"
	s.Profiles[0].Nodes = 6
	s.Profiles[0].Remote = true
	s.Profiles[0].Used = 128 << 30
	s.Profiles[0].Total = 500 << 30
	for i := range 60 {
		s.History = append(s.History, client.Sample{Up: int64(1+i%3) * 512000, Down: int64(2+i%7) * 1024000})
	}
	s.Connections = []client.Connection{{ID: "1", Host: "localhost:8080", Network: "TCP", Exit: "回环测试", Upload: 123, Download: 500}}
	s.Events = []string{"09:02:18     运行日志测试"}
	shot("dashboard", 1192, 778)
	shot("compact", 900, 600)
	s.Theme = "dark"
	shot("dashboard-dark", 1192, 778)
	s.Theme = "light"
	a.open("cmd")
	shot("cmd", 1192, 778)
	a.dismiss()
	a.Page = 1
	shot("nodes", 1192, 778)
	s.CompactDensity = true
	shot("nodes-compact", 1192, 778)
	shot("nodes-compact-small", 900, 600)
	a.Page = 0
	shot("dashboard-compact", 1192, 778)
	shot("dashboard-compact-small", 900, 600)
	s.FontSize = client.MaxFontSize
	for i := range pages {
		a.Page = i
		shot("large-"+string(rune('0'+i)), 900, 600)
	}
	s.FontSize = client.DefaultFontSize
	s.CompactDensity = false

	for i := 0; i < len(pages); i++ {
		a.Page = i
		shot("test-"+string(rune('0'+i)), 1010, 690)
	}
	for i := range settingTabs {
		a.openSetting(i)
		shot("settings-"+string(rune('0'+i)), 900, 600)
	}
}

func TestNodeCommands(t *testing.T) {
	s, a := startUI()
	s.Active = "p"
	s.Start = time.Now()
	s.Groups = []client.Group{{Name: "策略", Kind: "Selector", Now: "西站", Nodes: []client.Node{{Name: "东站", Kind: "Http"}, {Name: "西站", Kind: "Http"}}}}
	s.Profiles = []client.Profile{{ID: "p", Name: "本地测试"}}
	a.Page = 1
	view := ui.NewTester(a.View, 1192, 778)
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err, view.Texts())
		}
	}
	want := func(op, val string) {
		t.Helper()
		if len(s.actions) != 1 || s.actions[0].Op != op || s.actions[0].Value != val {
			t.Fatalf("want %s %s, got %+v", op, val, s.actions)
		}
		s.actions = nil
	}
	click("添加到常用 东站")
	want("favorite", "策略")
	click("测速 东站")
	want("test", "东站")
	click("东站")
	want("choose", "策略")
	click("一键测速")
	want("batch", "策略")
	click("连接概览")
	view.Key(ui.Cmd, ui.KeyK)
	view.Type("西站")
	view.Key(0, ui.KeyEnter)
	want("choose", "策略")
	click("最近 60 秒")
	if !view.HasText("最近 5 分钟") {
		t.Fatal(view.Texts())
	}
	click("切换出站节点")
	if a.modal != "pick" {
		t.Fatal(a.modal)
	}
	view.Type("东站")
	view.Key(0, ui.KeyEnter)
	want("choose", "策略")
	if !network.TunnelSupported() {
		return
	}
	click("TUN 模式")
	if a.modal != "switch" || len(s.actions) > 0 {
		t.Fatal("confirmation bypass", a.modal, s.actions)
	}
	view.Key(0, ui.KeyEscape)
	if a.opened || len(s.actions) > 0 {
		t.Fatal("cancelled switch")
	}
}
func TestImportForm(t *testing.T) {
	s, a := startUI()
	view := ui.NewTester(a.View, 900, 600)
	view.Key(ui.Cmd, ui.KeyI)
	view.Type("https://example.invalid/test")
	view.Key(0, ui.KeyEnter)
	if len(s.actions) != 1 || s.actions[0].Op != "import" || s.actions[0].Value != "https://example.invalid/test" {
		t.Fatal(s.actions, view.Texts())
	}
	s.Revision++
	s.Problem = "校验失败"
	view.Frame()
	if !a.opened || !view.HasText("校验失败") {
		t.Fatal("lost failed import", view.Texts())
	}
	view.Key(0, ui.KeyEscape)
	if a.url != "" {
		t.Fatal("retained URL")
	}
}

func TestNodeSpeedTestControls(t *testing.T) {
	s, a := startUI()
	s.Active = "p"
	s.Profiles = []client.Profile{{ID: "p", Name: "离线测速订阅"}}
	s.Groups = []client.Group{{Name: "主力组", Kind: "Selector", Now: "节点甲", Nodes: []client.Node{
		{Name: "节点甲", Kind: "Vless", Delay: 0},
		{Name: "节点乙", Kind: "Vless", Delay: 128},
	}}}
	a.Page = 1
	view := ui.NewTester(a.View, 1192, 778)

	// Both the initial test and a retest must work offline without selecting the node.
	if !view.HasText("一键测速") || !view.HasText("立即连接") || !view.HasText("测速") {
		t.Fatalf("missing speed test controls while offline: %v", view.Texts())
	}
	for _, name := range []string{"节点甲", "节点乙"} {
		if err := view.Click("测速 " + name); err != nil {
			t.Fatal(err)
		}
		if len(s.actions) != 1 || s.actions[0].Op != "test" || s.actions[0].Value != name {
			t.Fatalf("expected a test for %s only, got %+v", name, s.actions)
		}
		s.actions = nil
	}

	if err := view.Click("一键测速"); err != nil {
		t.Fatal(err)
	}
	if len(s.actions) != 1 || s.actions[0].Op != "batch" || s.actions[0].Value != "主力组" {
		t.Fatalf("expected batch action, got %+v", s.actions)
	}
	s.actions = nil

	// Testing in progress: card shows 测速中… and toolbar offers 取消测速.
	s.Busy = "正在测速 1 / 2"
	s.Testing = map[string]bool{"节点甲": true}
	view.Frame()
	if !view.HasText("测速中…") || !view.HasText("取消测速") {
		t.Fatalf("missing live testing feedback: %v", view.Texts())
	}
	if err := view.Click("取消测速"); err != nil {
		t.Fatal(err)
	}
	if len(s.actions) != 1 || s.actions[0].Op != "abort" {
		t.Fatalf("expected abort action, got %+v", s.actions)
	}
}

func TestOfflineToolbarFitsAtMaxFontSmallWindow(t *testing.T) {
	s, a := startUI()
	s.Active = "p"
	s.FontSize = client.MaxFontSize
	s.Profiles = []client.Profile{{ID: "p", Name: "大字号窗口测试"}}
	s.Groups = []client.Group{{Name: "主力组", Kind: "Selector", Now: "节点甲", Nodes: []client.Node{
		{Name: "节点甲", Kind: "Vless", Delay: 0},
	}}}
	a.Page = 1
	view := ui.NewTester(a.View, 900, 600)
	r, ok := view.Find("立即连接")
	if !ok || r.X+r.W > 884 {
		t.Fatalf("connect button clipped or missing at 900x600 18px offline: ok=%v rect=%+v", ok, r)
	}
}

func TestSidebarFooterStatusPortAndSettings(t *testing.T) {
	s, a := startUI()
	s.Port = 7890
	s.Scope = "system"
	view := ui.NewTester(a.View, 1192, 778)

	// Disconnected footer shows connection status + 127.0.0.1:7890, and replaces old Mihomo block.
	if !view.HasText("127.0.0.1:7890") || !view.HasText("未连接") || view.HasText("Mihomo") {
		t.Fatalf("unexpected offline sidebar footer texts: %v", view.Texts())
	}

	// Connected footer updates status text and keeps gear icon positioned to the right of the port address.
	s.Active = "p"
	s.Profiles = []client.Profile{{ID: "p", Name: "订阅"}}
	s.Start = time.Now()
	view.Frame()
	if !view.HasText("已连接 · 系统代理") || !view.HasText("127.0.0.1:7890") {
		t.Fatalf("unexpected online sidebar footer texts: %v", view.Texts())
	}
	portRect, okPort := view.Find("127.0.0.1:7890")
	gearRect, okGear := view.Find("系统设置")
	if !okPort || !okGear || gearRect.X <= portRect.X {
		t.Fatalf("expected settings icon button to the right of status/port: port=%+v gear=%+v", portRect, gearRect)
	}
	// Immersive footer: surface behind the footer row at rest must match the sidebar shell, not an opaque card.
	shellCol := colors(false).shell
	sampleX := int(gearRect.X) - 4
	sampleY := int(gearRect.Y + gearRect.H/2)
	got := view.Image().RGBAAt(sampleX, sampleY)
	if got.R != shellCol.R || got.G != shellCol.G || got.B != shellCol.B {
		t.Fatalf("expected immersive shell background %v at (%d,%d), got %v", shellCol, sampleX, sampleY, got)
	}

	// Clicking right-side settings icon navigates to settings page; also works when sidebar is collapsed.
	if err := view.Click("系统设置"); err != nil || a.Page != settingsPage {
		t.Fatalf("settings icon click failed: err=%v page=%d", err, a.Page)
	}
	a.backToWorkspace()
	a.collapsed = true
	view.Frame()
	if err := view.Click("系统设置"); err != nil || a.Page != settingsPage {
		t.Fatalf("collapsed settings icon click failed: err=%v page=%d", err, a.Page)
	}
}
