package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
	"myclash/internal/insight"
)

func TestNetworkTools(t *testing.T) {
	s, a := startUI()
	s.Start = time.Now()
	s.Theme = "dark"
	s.Active = "p"
	s.Profiles = []client.Profile{{ID: "p", Name: "界面测试数据"}}
	s.Groups = []client.Group{{Name: "策略", Kind: "Selector", Now: "西站", Nodes: []client.Node{{Name: "东站", Kind: "Http", Delay: 42}, {Name: "西站", Kind: "Http", Delay: -2}}}}
	s.Connections = []client.Connection{{ID: "id", Host: "example.org:443", IP: "192.0.2.1", Process: "Example", Network: "TCP", Rule: "DomainSuffix(example.org)", Exit: "东站 ← 策略"}}
	s.Round = 1
	s.Readings = map[string][]insight.Reading{"东站": insight.Add(nil, 42, 1), "西站": insight.Add(nil, -2, 1)}
	a.Page = 1
	v := ui.NewTester(a.View, 900, 600)
	shot := func(name string) {
		dir := os.Getenv("MYCLASH_SHOTS")
		if dir == "" {
			return
		}
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		f, e := os.Create(filepath.Join(dir, name+".png"))
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if e = png.Encode(f, v.Image()); e != nil {
			t.Fatal(e)
		}
	}
	click := func(name string) {
		t.Helper()
		if e := v.Click(name); e != nil {
			t.Fatal(name, e, v.Texts())
		}
	}
	shot("tool-nodes")
	click("只看可用")
	if v.HasText("西站") {
		t.Fatal("failed node still visible")
	}
	click("选最快")
	if len(s.actions) != 1 || s.actions[0].Text != "东站" {
		t.Fatal(s.actions)
	}
	a.Navigate(3)
	v.Frame()
	click("暂停")
	shot("tool-connections")
	click("详情 example.org:443")
	shot("tool-detail")
	click("固定分流")
	shot("tool-rule")
	click("保存并重连")
	if len(s.actions) != 2 || s.actions[1].Overrides.Rules[0].Domain != "example.org" {
		t.Fatal(s.actions)
	}
	a.openSetting(diagnosticsTab)
	v.Frame()
	shot("tool-diagnostics")
	click("开始检测")
	if len(s.actions) != 3 || s.actions[2].Op != "diagnose" {
		t.Fatal(s.actions)
	}
}
