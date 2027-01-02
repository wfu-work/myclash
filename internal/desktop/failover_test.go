package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
)

func TestFailoverEditor(t *testing.T) {
	s, a := startUI()
	s.Start = time.Now()
	s.Theme = "dark"
	s.Active = "p"
	s.Profiles = []client.Profile{{ID: "p", Name: "测试订阅"}}
	s.Groups = []client.Group{{Name: "手动选择", Kind: "Selector", Now: "香港", Nodes: []client.Node{{Name: "香港", Kind: "Http"}, {Name: "新加坡", Kind: "VLESS"}, {Name: "DIRECT", Kind: "Direct"}}}}
	a.openSetting(proxyTab)
	v := ui.NewTester(a.View, 900, 600)
	click := func(name string) {
		t.Helper()
		if e := v.Click(name); e != nil {
			t.Fatal(e, name, v.Texts())
		}
	}
	shot := func(name string) {
		if dir := os.Getenv("MYCLASH_SHOTS"); dir != "" {
			if e := os.MkdirAll(dir, 0755); e != nil {
				t.Fatal(e)
			}
			out, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer out.Close()
			if err = png.Encode(out, v.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	shot("pool-settings")
	click("管理节点池")
	click("启用自动切换")
	click("恢复后回切")
	shot("pool-editor")
	click("选择节点")
	if v.HasText("DIRECT") {
		t.Fatal("included DIRECT")
	}
	click("备用节点 新加坡")
	shot("pool-nodes")
	click("完成")
	click("保存")
	if len(s.actions) != 1 || s.actions[0].Failover == nil {
		t.Fatal(s.actions)
	}
	f := s.actions[0].Failover
	if !f.Enabled || !f.Restore || len(f.Nodes) != 2 || f.Group != "手动选择" {
		t.Fatal(f)
	}
}
