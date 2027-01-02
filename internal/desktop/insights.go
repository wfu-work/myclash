package desktop

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"myclash/internal/client"
	"myclash/internal/insight"
)

type toolsState struct {
	available            bool
	site, target         string
	paused, closed       bool
	frozen               []client.Connection
	grouping             string
	connection           client.Connection
	draft                insight.Rule
	ruleIndex            int
	draftFinal, draftDNS string
	profile              string
}

func (f *frame) delayTip(n client.Node) string {
	h := f.s.Readings[n.Name]
	if len(h) == 0 {
		return "点击重新测速"
	}
	var total, ok int
	var values []string
	for _, v := range h {
		switch {
		case v.MS > 0:
			total += v.MS
			ok++
			values = append(values, strconv.Itoa(v.MS))
		case v.MS == -1:
			values = append(values, "超时")
		default:
			values = append(values, "失败")
		}
	}
	summary := fmt.Sprintf("最近 %d 次 · 成功率 %d%%", len(h), 100*ok/len(h))
	if ok > 0 {
		summary += fmt.Sprintf(" · 平均 %d ms", total/ok)
	}
	return summary + "\n" + strings.Join(values, " / ") + "\n" + time.UnixMilli(h[0].At).Format("01-02 15:04:05") + " · " + insight.Target(f.s.DelayURL) + "\n点击重新测速"
}

func (f *frame) probeSettings() {
	s := f.s
	f.settingGroup("出口与网站检测", func() {
		running := s.Busy == "正在检测网络"
		hint := "直连和当前路由分别访问 Cloudflare 查询出口。网站经本地端口访问，规则可能选择直连。"
		if !s.Online() {
			hint = "连接后可检测出口和网站响应。"
		}
		f.settingRow("网络诊断", hint, func() {
			if running {
				f.btn("cancelDiag", "取消检测", nil, "normal", false, func() { f.do("abort", "") })
			} else {
				f.btn("runDiag", "开始检测", pulseIcon, "primary", f.busy() || !s.Online(), func() { f.do("diagnose", f.site) })
			}
		})
		f.line()
		ui.Column(f.c).Padding(12, 0).Gap(8).Children(func() {
			f.text("Google、GitHub、YouTube、ChatGPT、Claude、Apple", 12, 400, f.p.sub)
			f.input("custom-site", &f.site).Height(34).Placeholder("可选 · 自定义网站，如 https://example.com").Label("自定义网站").MaxLength(1024)
		})
		if s.Report.At == 0 {
			return
		}
		f.line()
		f.settingRow("上次检测 · "+time.UnixMilli(s.Report.At).Format("01-02 15:04:05"), s.Report.Advice, func() {})
		for i, r := range s.Report.Results {
			f.line()
			ui.Row(f.c.Key("probe-" + strconv.Itoa(i))).Height(38).AlignItems(ui.Center).Gap(8).Children(func() {
				col := f.p.green
				if !r.OK {
					col = f.p.amber
				}
				ui.Box(f.c).Size(6, 6).Radius(3).Background(col)
				f.text(r.Name, 13, 400, f.p.sub).MinWidth(0).Tooltip(r.Name)
				ui.Spacer(f.c)
				f.text(r.Value, 13, 500, f.p.ink).MinWidth(0).Tooltip(r.Value)
			})
		}
		f.paragraph("HTTP 状态码仅反映这次请求。IPv6 失败也可能由当前网络、规则或目标引起。", 12, f.p.muted)
		ui.Box(f.c).Height(12)
	})
}

func (f *frame) routes() {
	s := f.s
	f.settingGroup("节点测速", func() {
		f.settingRow("测速地址", insight.Target(s.DelayURL), func() {
			f.btn("delay-target", "更改", nil, "normal", f.busy(), func() { f.target = insight.Target(s.DelayURL); f.open("target") })
		})
	})
	if s.Active == "" {
		return
	}
	f.settingGroup("自定义分流", func() {
		f.settingRow(s.ActiveProfile().Name, "规则模式下从上到下优先匹配。仅保存在本机，更新订阅时保留。", func() {
			f.btn("add-route", "添加规则", plus, "normal", f.busy(), func() { f.editRule(-1, "") })
		})
		for i, r := range s.Overrides.Rules {
			f.line()
			kind := "精确域名"
			if r.Suffix {
				kind = "域名后缀"
			}
			if r.Disabled {
				kind += " · 已停用"
			}
			f.settingRow(r.Domain, kind+" → "+r.Target, func() {
				f.btn(fmt.Sprint("edit-", i), "编辑", right, "link", f.busy(), func() { f.editRule(i, "") })
			})
		}
	})
	f.settingGroup("配置覆写", func() {
		o := s.Overrides
		f.settingRow("默认出口与 DNS", "未匹配流量 → "+inherited(o.Final)+"　·　DNS → "+inherited(o.DNS), func() {
			f.btn("override", "更改", nil, "normal", f.busy(), func() {
				f.profile = s.Active
				f.draftFinal = inherited(o.Final)
				f.draftDNS = inherited(o.DNS)
				f.open("override")
			})
		})
		if s.CanUndo {
			f.line()
			f.settingRow("撤销上次修改", "恢复上一次保存的分流规则和配置覆写。", func() {
				f.btn("undo", "撤销", nil, "link", f.busy(), func() { f.profile = s.Active; f.open("undo") })
			})
		}
	})
}

const useProfile = "跟随配置"

func inherited(s string) string {
	if s == "" {
		return useProfile
	}
	return s
}
func overrideValue(s string) string {
	if s == useProfile {
		return ""
	}
	return s
}

func (f *frame) editRule(i int, host string) {
	f.profile = f.s.Active
	f.ruleIndex = i
	f.draft = insight.Rule{Domain: host, Target: "DIRECT"}
	if i >= 0 {
		f.draft = f.s.Overrides.Rules[i]
	}
	f.open("route")
}

func (f *frame) toolsDialog() {
	c, s, p := f.c, f.s, f.p
	if f.modal == "connection" {
		f.connectionDialog()
		return
	}
	if f.modal == "target" {
		ui.Column(c).Padding(20).Gap(10).Children(func() {
			f.input("target", &f.target).Label("测速地址").Height(35).MaxLength(1024)
			f.paragraph("填写支持 HEAD 请求的 HTTP 或 HTTPS 地址。更改后清空原测速历史。", 12, p.sub)
		})
		f.footer(func() {
			_, e := insight.URL(f.target)
			f.btn("default", "恢复默认", nil, "link", false, func() { f.target = insight.DefaultTarget })
			f.cancelBtn()
			f.btn("save", "保存", nil, "primary", f.busy() || e != nil, func() { f.do("delayURL", f.target); f.dismiss() })
		})
		return
	}
	options := []string{"DIRECT", "REJECT"}
	for _, g := range s.Groups {
		if g.Name != "GLOBAL" && !strings.ContainsAny(g.Name, ",\r\n") {
			options = append(options, g.Name)
		}
	}
	o := s.Overrides
	var err error
	ui.Column(c).Padding(16, 20).Gap(12).Children(func() {
		switch f.modal {
		case "route":
			f.input("domain", &f.draft.Domain).Label("域名").Placeholder("例如 github.com").Height(34).MaxLength(254)
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				match := "精确域名"
				if f.draft.Suffix {
					match = "域名后缀"
				}
				ui.Select(c.Key("match"), &match, []string{"精确域名", "域名后缀"}).Width(132).Height(32).Label("匹配方式").OnChange(func() { f.draft.Suffix = match == "域名后缀" })
				ui.Select(c.Key("policy"), &f.draft.Target, options).Grow(1).Height(32).Label("策略组")
			})
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				f.text("启用规则", 13, 500, p.ink)
				ui.Spacer(c)
				f.switcher("rule-enabled", "启用规则", !f.draft.Disabled, false, func() { f.draft.Disabled = !f.draft.Disabled })
			})
			f.text(map[bool]string{false: "已停用", true: "已启用"}[!f.draft.Disabled]+" · "+f.draft.Line(), 12, 500, p.blue).Tooltip(f.draft.Line())
			o, err = o.Put(f.ruleIndex, f.draft)
			if err != nil && f.draft.Domain != "" {
				f.text(err.Error(), 12, 400, p.red)
			}
			f.paragraph("仅在规则模式生效。域名后缀包含所有子域名，相同匹配会被替换。", 12, p.sub)
		case "override":
			f.text("未匹配流量的出口 · 替换 MATCH", 13, 500, p.ink)
			ui.Select(c.Key("match-policy"), &f.draftFinal, append([]string{useProfile}, options...)).Height(32).Label("默认出口")
			f.text("首选 DNS · 通过 HTTPS 查询", 13, 500, p.ink)
			ui.Select(c.Key("dns-policy"), &f.draftDNS, []string{useProfile, "1.1.1.1", "8.8.8.8", "223.5.5.5"}).Height(32).Label("首选 DNS")
			o.Final, o.DNS = overrideValue(f.draftFinal), overrideValue(f.draftDNS)
		case "undo":
			f.paragraph("确认恢复上一次保存的分流和 DNS 配置？", 14, p.ink)
		}
		if s.Online() {
			f.paragraph("保存会断开并重新连接，期间部分应用可能直连。", 12, p.amber)
		}
	})
	f.footer(func() {
		locked := f.busy() || s.Active != f.profile
		submit := func(o insight.Overrides) {
			op := "overrides"
			if f.modal == "undo" {
				op = "undoOverrides"
			}
			f.dispatch(client.Action{Op: op, Value: f.profile, Overrides: &o})
			f.dismiss()
		}
		if f.modal == "route" && f.ruleIndex >= 0 && f.ruleIndex < len(s.Overrides.Rules) {
			label := "删除规则"
			if s.Online() {
				label = "删除并重连"
			}
			f.btn("delete", label, nil, "danger", locked, func() {
				next := s.Overrides
				next.Rules = slices.Delete(slices.Clone(next.Rules), f.ruleIndex, f.ruleIndex+1)
				submit(next)
			})
		}
		f.cancelBtn()
		title := "保存"
		if s.Online() {
			title = "保存并重连"
		}
		if f.modal == "undo" {
			title = "确认撤销"
			if s.Online() {
				title += "并重连"
			}
		}
		f.btn("save", title, nil, "primary", locked || err != nil, func() { submit(o) })
	})
}

func (f *frame) connectionDialog() {
	v := f.connection
	if !f.paused && v.Closed.IsZero() {
		for _, rows := range [][]client.Connection{f.s.Connections, f.s.Recent} {
			for _, live := range rows {
				if live.ID == v.ID {
					v = live
				}
			}
		}
	}
	end := v.Sampled
	if !v.Closed.IsZero() {
		end = v.Closed
	}
	ui.Scroll(f.c.Key("conn-detail")).Scrollbars(false).Height(min(396, f.h-190)).Padding(0, 20).Children(func() {
		field := func(label, value string) {
			if value == "" {
				value = "未报告"
			}
			f.field(label, value)
		}
		field("目标地址", v.Host)
		field("应用", v.Process)
		field("目标 IP", v.IP)
		field("命中规则", v.Rule)
		field("出站链路", v.Exit)
		if !v.Start.IsZero() && !end.IsZero() {
			field("连接时长", end.Sub(v.Start).Round(time.Second).String())
		}
		if v.Closed.IsZero() {
			field("实时速率", "↓ "+bytesText(v.DownRate)+"/s   ↑ "+bytesText(v.UpRate)+"/s")
		} else {
			field("关闭时间", end.Format("15:04:05"))
		}
		field("累计流量", "↓ "+bytesText(v.Download)+"   ↑ "+bytesText(v.Upload))
	})
	f.footer(func() {
		f.btn("copy-host", "复制域名", nil, "ghost", v.Domain() == "", func() { mygo.Clipboard.WriteText(v.Domain()) })
		f.btn("copy-ip", "复制 IP", nil, "ghost", v.IP == "", func() { mygo.Clipboard.WriteText(v.IP) })
		f.btn("pin", "固定分流", rules, "primary", v.Domain() == "" || f.busy(), func() { f.editRule(-1, v.Domain()) })
	})
}
