package desktop

import (
	"strconv"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"myclash/internal/network"
)

func (f *frame) proxySettings() {
	c, p, s := f.c, f.p, f.s
	f.settingGroup("代理范围", func() {
		for i, opt := range scopes {
			if i > 0 {
				f.line()
			}
			unavailable := !network.ScopeSupported(opt.key)
			active := s.Scope == opt.key
			col, hint := p.ink, scopeHelp(opt.key, s.Port)
			if unavailable {
				col, hint = p.muted, "当前平台暂不支持"
			} else if active {
				col = p.blue
			}
			row := ui.ButtonBase(c.Key("scope-"+opt.key)).Height(f.density(74, 60)).Gap(13).Padding(0, 6).Radius(8).Label(opt.label).Disabled(f.busy() || unavailable).Cursor(ui.CursorPointer)
			if row.Hovered() && !unavailable {
				row.Background(p.tint)
			}
			row.Children(func() {
				f.icon([]*ui.SVG{terminalIcon, globe, shield}[i], 19, col)
				ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
					f.text(opt.label, 13.5, 500, col)
					f.text(hint, 12.5, 400, p.muted).MinWidth(0).Tooltip(hint)
				})
				if active {
					f.mark()
				} else {
					ui.Box(c).Size(15, 15).Radius(8).Border(1, p.muted.Alpha(.45))
				}
			}).OnClick(func() {
				if !active {
					f.requestSwitch("scope", opt.key)
				}
			})
		}
	})
	f.settingGroup("路由模式", func() {
		hint := "根据订阅中的分流规则选择出口。"
		switch s.Mode {
		case "global":
			hint = "通过 GLOBAL 代理组选择统一出口。"
		case "direct":
			hint = "流量直接访问目标地址，不经过代理节点。"
		}
		f.settingRow("默认路由", hint, func() { f.segments("mode", modes, s.Mode, 60, f.busy()) })
		if s.Mode != "direct" && s.Active != "" {
			f.line()
			f.settingRow("代理节点", "在代理组中选择节点或测试延迟。", func() {
				f.btn("nodes", "选择节点", right, "link", f.busy(), func() { f.Navigate(1) })
			})
		}
	})
	f.failoverSettings()
	if s.Active != "" {
		f.settingGroup("场景模式", func() {
			f.settingRow("切换场景", "保存当前订阅、节点、路由和备用节点池，方便下次切换。", func() {
				f.btn("manage-scenes", "管理场景", right, "link", f.busy(), f.openScenes)
			})
		})
	}
	f.routes()
	if s.Pending {
		f.restoreSettings()
	}
}

func (f *frame) portSettings() {
	s := f.s
	if s.Port <= 0 {
		hint := "正在读取配置…"
		if s.Locked {
			hint = "无法读取端口配置，请检查本地配置库。"
		}
		f.settingGroup("本地代理", func() { f.field("混合端口", hint) })
		return
	}
	addr := "127.0.0.1:" + strconv.Itoa(s.Port)
	copyValue := func(value, msg string) func() {
		return func() { mygo.Clipboard.WriteText(value); f.feedback(msg) }
	}
	cmd := "export http_proxy=http://" + addr + " https_proxy=http://" + addr + " all_proxy=socks5h://" + addr
	f.settingGroup("本地代理", func() {
		hint := "HTTP 和 SOCKS5 共用一个端口，范围为 1024 至 65535。"
		if s.Online() {
			hint = "正在使用此端口，请先断开连接再修改。"
		}
		f.settingRow("混合端口", hint, func() {
			f.text(strconv.Itoa(s.Port), 14, 600, f.p.ink)
			f.btn("port", "修改端口", nil, "normal", s.Online() || f.busy(), func() { f.open("port") })
		})
		f.line()
		f.settingRow("监听地址", "仅本机应用可以访问。", func() {
			f.text(addr, 13, 500, f.p.sub).Selectable()
			f.btn("copy", "复制地址", copyIcon, "normal", false, copyValue(addr, "已复制本机代理地址"))
		})
	})
	f.settingGroup("终端代理", func() {
		f.settingRow("Shell 环境变量", "连接后在 Bash 或 Zsh 中运行，仅影响当前终端及其子进程。", func() {
			f.btn("cmd", "复制终端命令", copyIcon, "normal", false, copyValue(cmd, "已复制终端代理命令"))
		})
		ui.Column(f.c).Padding(0, 0, 16, 0).Children(func() {
			ui.Box(f.c).Radius(8).Background(f.p.field).Padding(14).Children(func() {
				ui.Text(f.c, cmd).Font("monospace").FontSize(f.typeSize(12.5)).TextColor(f.p.sub).Selectable()
			})
		})
	})
}

func (f *frame) subscriptionSettings() {
	s := f.s
	a := s.ActiveProfile()
	f.settingGroup("自动更新", func() {
		f.settingSwitch("daily", "每天更新订阅", "距上次更新满 24 小时后，客户端会在未连接时刷新当前远程订阅。", s.Daily)
	})
	f.settingGroup("当前订阅", func() {
		if a.ID == "" {
			f.settingRow("尚未导入订阅", "支持 HTTPS 订阅地址和本地 YAML 文件。", func() {
				f.btn("import", "导入订阅", plus, "primary", f.busy(), func() { f.open("import") })
			})
			return
		}
		hint := "本地文件需手动重新读取。"
		if a.Remote {
			hint = "远程订阅。"
		}
		if s.Online() {
			hint += "请先断开连接再更新。"
		}
		f.settingRow(a.Name, hint, func() {
			f.btn("refresh", "立即更新", reload, "normal", s.Online() || f.busy(), func() { f.do("refresh", a.ID) })
		})
		f.line()
		stamp := "暂无记录"
		if !a.Updated.IsZero() {
			stamp = a.Updated.Local().Format("2006-01-02 15:04")
		}
		f.field("上次更新", stamp)
		f.line()
		f.field("到期时间", expiry(a))
		f.line()
		f.settingRow("全部订阅", "共 "+strconv.Itoa(len(s.Profiles))+" 份，可切换订阅或批量更新。", func() {
			f.btn("profiles", "管理订阅", right, "link", false, func() { f.Navigate(2) })
		})
	})
}
