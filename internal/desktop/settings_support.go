package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const Version = "0.1.2"

func (f *frame) restoreSettings() {
	f.settingGroup("系统代理恢复", func() {
		f.settingRow("检测到未恢复的代理设置", "将尝试恢复 myclash 接管前的系统代理配置。", func() {
			f.btn("restore", "重试恢复系统代理", reload, "normal", f.s.Busy != "", func() { f.do("restore", "") })
		})
	})
}

func (f *frame) diagnosticSettings() {
	c, p, s := f.c, f.p, f.s
	if s.Pending {
		f.restoreSettings()
	}
	f.probeSettings()
	f.settingGroup("运行状态", func() {
		status, col := "已停止", p.muted
		if s.Online() {
			status, col = "运行中", p.green
		}
		f.settingRow("Mihomo 内核", s.Version, func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(7, 7).Radius(4).Background(col)
				f.text(status, 13, 500, col)
			})
		})
		f.line()
		f.field("代理范围", label(scopes, s.Scope))
		f.line()
		f.field("路由模式", label(modes, s.Mode))
		f.line()
		f.field("活动连接", strconv.Itoa(len(s.Connections)))
		if s.Problem != "" {
			f.line()
			f.settingRow("最近一次异常", s.Problem, func() { f.icon(infoIcon, 16, p.red) })
		}
	})
	f.settingGroup("运行日志", func() {
		f.settingRow("本次运行", fmt.Sprintf("已记录 %d 条事件，最多保留最近 100 条。", len(s.Events)), func() {
			f.btn("logs", "查看运行日志", right, "normal", false, func() { f.Navigate(4) })
		})
		if len(s.Events) > 0 {
			f.line()
			f.settingRow("清空记录", "仅清除本次运行的日志。", func() {
				f.btn("clearLogs", "清空日志", nil, "danger", f.busy(), func() { f.unread = false; f.do("clearLogs", "") })
			})
		}
	})
}

func (f *frame) aboutSettings() {
	c, p := f.c, f.p
	osName := map[string]string{"darwin": "macOS", "linux": "Linux", "windows": "Windows"}[runtime.GOOS]
	if osName == "" {
		osName = runtime.GOOS
	}
	ui.Row(c).Padding(18, 0).AlignItems(ui.Center).Gap(17).Children(func() {
		ui.Box(c).Size(62, 62).Draw(func(g *ui.Painter, r ui.Rect) { plane(g, r.X, r.Y, r.W, false) })
		ui.Column(c).Gap(6).Children(func() {
			f.text("myclash", 24, 600, p.ink)
			f.text("版本 "+Version+"  ·  "+osName+" "+runtime.GOARCH, 13, 400, p.sub)
		})
	})
	f.settingGroup("版本信息", func() {
		f.field("客户端", "myclash "+Version)
		f.line()
		f.field("运行环境", runtime.Version())
		f.line()
		version := f.s.Version
		if version == "" {
			version = "连接后显示运行版本"
		}
		f.field("Mihomo", version)
	})
	f.settingGroup("开源组件", func() {
		f.settingRow("第三方许可", "查看 MyGo、Mihomo 等组件的许可文本和来源。", func() {
			f.btn("licenses", "打开许可目录", folders, "normal", false, f.openLicenses)
		})
	})
}

func (f *frame) openLicenses() {
	if exe, err := os.Executable(); err == nil {
		base := filepath.Dir(exe)
		for _, dir := range []string{filepath.Join(base, "../Resources/licenses"), filepath.Join(base, "../licenses"), filepath.Join(base, "licenses")} {
			if _, err := os.Stat(filepath.Join(dir, "NOTICE.md")); err == nil {
				if mygo.Shell.OpenPath(dir) == nil {
					return
				}
				break
			}
		}
	}
	f.feedback("未找到许可目录，请查看项目中的 licenses 文件夹")
}
