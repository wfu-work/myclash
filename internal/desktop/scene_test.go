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

func TestSceneEditor(t *testing.T) {
	s, a := startUI()
	s.Theme = "dark"
	s.Active = "p"
	s.Profiles = []client.Profile{{ID: "p", Name: "测试订阅"}}
	s.Groups = []client.Group{{Name: "手动选择", Kind: "Selector", Now: "香港", Nodes: []client.Node{{Name: "香港", Kind: "Http"}}}}
	v := ui.NewTester(a.View, 900, 600)
	click := func(name string) {
		t.Helper()
		if err := v.Click(name); err != nil {
			t.Fatal(err, name, v.Texts())
		}
	}
	shot := func(name string) {
		if dir := os.Getenv("MYCLASH_SHOTS"); dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			out, err := os.Create(filepath.Join(dir, "scene-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer out.Close()
			if err = png.Encode(out, v.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	click("场景")
	click("保存当前配置")
	click("工作")
	shot("save")
	click("保存")
	if len(s.actions) != 1 || s.actions[0].Scene == nil || s.actions[0].Scene.Name != "工作" || s.actions[0].Scene.Op != "create" {
		t.Fatal(s.actions)
	}
	s.Start = time.Now()
	s.Scenes = []insight.SceneSummary{{ID: "s", ProfileID: "p", Name: "工作", Environment: insight.Environment{Mode: "rule", Scope: "system"}, Group: "手动选择", Node: "香港", Groups: 2, Rules: 3, Automatic: true},
		{ID: "v", ProfileID: "p", Name: "影音", Environment: insight.Environment{Mode: "global", Scope: "local"}, Node: "新加坡", Matches: true}}
	click("场景")
	shot("list")
	click("查看")
	shot("detail")
	click("重命名")
	click("返回")
	click("删除")
	click("返回")
	click("用当前配置更新")
	click("返回")
	click("应用并重连")
	if len(s.actions) != 2 || s.actions[1].Scene == nil || s.actions[1].Scene.Op != "apply" || !s.actions[1].Reconnect {
		t.Fatal(s.actions)
	}
}
