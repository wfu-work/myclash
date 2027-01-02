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
)

func (f *frame) openFile() {
	a := f.App
	paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.Window, Title: "选择 Clash 配置", Filters: []mygo.FileFilter{{Name: "Clash YAML", Extensions: []string{"yaml", "yml"}}}})
	if e != nil {
		a.feedback("无法打开文件选择器")
		return
	}
	if len(paths) == 0 {
		return
	}
	a.importing = true
	a.dismissed = ""
	a.dispatch(client.Action{Op: "file", Value: paths[0], Text: strings.TrimSpace(a.name)})
}

func (f *frame) empty(icon *ui.SVG, title, hint, action string, fn func()) {
	p, c := f.p, f.c
	ui.Column(c).Height(max(216, f.h*.38)).Shrink(0).Center().Gap(11).Children(func() {
		f.icon(icon, 33, p.muted)
		f.text(title, 16, 600, p.ink)
		f.text(hint, 13, 400, p.sub)
		if action != "" {
			ui.Box(c).Height(1)
			f.btn("empty", action, nil, "normal", f.s.Busy != "" || f.s.Locked, fn)
		}
	})
}

func (f *frame) search() {
	if f.input("search", &f.filter).Height(32).Grow(1).MinWidth(0).Label("搜索").Placeholder([]string{"", "搜索节点或协议", "", "搜索域名、应用或规则", "搜索日志"}[f.Page]).Changed() {
		f.pageNum = 0
	}
}
func (f *frame) matches(v string) bool {
	return strings.Contains(strings.ToLower(v), strings.ToLower(strings.TrimSpace(f.filter)))
}
func (f *frame) paginate(count int) (int, int) {
	const size = 30
	last := max(0, (count-1)/size)
	idx := max(0, min(f.pageNum, last))
	if count > size {
		ui.Row(f.c).AlignItems(ui.Center).Gap(6).Children(func() {
			f.text(fmt.Sprintf("共 %d 项", count), 12, 400, f.p.sub)
			ui.Spacer(f.c)
			f.btn("prev", "上一页", nil, "ghost", idx == 0, func() { f.pageNum = idx - 1 })
			f.text(fmt.Sprintf("%d / %d", idx+1, last+1), 12, 500, f.p.ink)
			f.btn("next", "下一页", nil, "ghost", idx == last, func() { f.pageNum = idx + 1 })
		})
	}
	return idx * size, min(count, (idx+1)*size)
}

func (f *frame) choose(g client.Group, n client.Node) {
	if f.busy() {
		return
	}
	if g.Kind != "Selector" {
		f.feedback("此策略组由内核自动选择")
		return
	}
	f.dispatch(client.Action{Op: "choose", Value: g.Name, Text: n.Name})
}
func (f *frame) proxies() {
	s, c, p := f.s, f.c, f.p
	if s.Active == "" {
		f.empty(nodes, "尚未添加节点", "导入 Clash 订阅后选择节点。", "导入订阅", f.Toggle)
		return
	}
	if len(s.Groups) == 0 {
		if !s.Online() {
			f.empty(nodes, "连接后加载节点集合", "动态节点由 Mihomo 在连接时加载。", "立即连接", f.Toggle)
		} else {
			f.empty(nodes, "未找到代理组", "请检查订阅中的代理组定义。", "管理订阅", func() { f.Navigate(2) })
		}
		return
	}
	g := f.groupView()
	fav := f.favorites(g)
	source := g.Nodes
	if f.onlyFav {
		source = fav
	}
	rows := make([]client.Node, 0, len(source))
	for _, n := range source {
		if (!f.available || s.Available(n)) && f.matches(n.Name+" "+n.Kind) {
			rows = append(rows, n)
		}
	}
	visible := g
	visible.Nodes = rows
	best := s.Best(visible)
	ui.Row(c).AlignItems(ui.Center).Gap(10).Height(f.density(40, 36)).Children(func() {
		ui.Row(c).Radius(8).Padding(3).Background(p.field).Children(func() {
			for i, title := range []string{fmt.Sprintf("全部节点 %d", len(g.Nodes)), fmt.Sprintf("常用 %d", len(fav))} {
				b := f.btn("subset-"+strconv.Itoa(i), title, nil, "ghost", false, func() { f.onlyFav = i == 1; f.pageNum = 0 }).Height(26).Padding(0, 11).Radius(6)
				if f.onlyFav == (i == 1) {
					b.Background(p.sheet).Shadow(0, 1, 3, 0, ui.RGBA(10, 32, 69, .15))
				}
			}
		})
		ui.Row(c).Grow(1).MinWidth(24 + 7*float32(s.FontSize)).MaxWidth(195).Children(f.search)
		ui.Spacer(c)
		title := "按延迟排序"
		if f.fastest {
			title = "恢复原序"
		}
		f.btn("sort", title, swap, "normal", false, func() { f.fastest = !f.fastest; f.pageNum = 0 })
		if len(s.Testing) > 0 || strings.HasPrefix(s.Busy, "正在测速") {
			f.btn("abort-test", "取消测速", closeIcon, "normal", false, func() { f.do("abort", "") })
		} else {
			batchStyle := "primary"
			if !s.Online() {
				batchStyle = "normal"
			}
			f.btn("batch", "一键测速", speed, batchStyle, f.busy(), func() { f.do("batch", g.Name) })
		}
		if !s.Online() {
			f.btn("connect", "立即连接", power, "primary", f.busy(), f.Toggle)
		}
	})
	ui.Row(c).AlignItems(ui.Center).Gap(9).Children(func() {
		f.icon(rules, 16, p.sub)
		f.text(s.ActiveProfile().Name, 12.5, 600, p.sub).MaxWidth(f.w * .22).Tooltip(s.ActiveProfile().Name)
		opts := make([]string, 0, len(s.Groups))
		for _, v := range s.Groups {
			opts = append(opts, v.Name)
		}
		selected := g.Name
		ui.Select(c.Key("groups"), &selected, opts).Width(161).Height(30).Label("选择代理组").OnChange(func() { f.group = selected; f.filter = ""; f.pageNum = 0 })
		hint := "手动选择"
		switch {
		case g.Kind != "Selector":
			hint = "内核自动选择 · " + g.Kind
		case s.Mode == "direct":
			hint = "选择后切回规则模式"
		case s.Mode == "global" && g.Name != "GLOBAL":
			hint = "全局出口由 GLOBAL 决定"
		case !s.Online():
			hint = "连接时应用选择"
		}
		if s.Failover.Enabled && s.Failover.Group == g.Name {
			hint = "自动切换 · " + watchSummary(s)
		}
		f.text(hint, 12, 400, p.muted).Grow(1).MinWidth(0).Tooltip(hint)
		if s.Round > 0 || len(s.Readings) > 0 || f.available {
			filter := "只看可用"
			if f.available {
				filter = "显示全部"
			}
			f.btn("available", filter, nil, "ghost", false, func() { f.available = !f.available; f.pageNum = 0 }).Padding(0, 6)
			if best.Name != "" && len(s.Testing) == 0 {
				f.btn("best", "选最快", nil, "link", f.busy() || g.Now == best.Name, func() { f.choose(g, best) }).Padding(0, 6).Tooltip(best.Name + " · " + strconv.Itoa(best.Delay) + " ms")
			}
		}
		f.btn("change-sub", "切换订阅", folders, "ghost", false, func() { f.Navigate(2) })
	})
	if f.fastest {
		rank := func(d int) int {
			if d <= 0 {
				return 1000000
			}
			return d
		}
		slices.SortStableFunc(rows, func(a, b client.Node) int { return rank(a.Delay) - rank(b.Delay) })
	}
	if len(rows) == 0 {
		f.empty(searchIcon, "没有匹配的节点", "试试其他名称或筛选条件。", "清除筛选", func() { f.filter = ""; f.onlyFav = false; f.available = false })
		return
	}
	lo, hi := f.paginate(len(rows))
	gap := f.density(12, 8)
	// Leave room for the protocol, line tag and delay at larger type sizes.
	columnWidth := f.density(250, 224) + 13*float32(max(0, s.FontSize-client.DefaultFontSize))
	cols := min(4, max(2, int((f.w+gap)/columnWidth)))
	ui.Column(c).Gap(gap).Shrink(0).Children(func() {
		for i := lo; i < hi; i += cols {
			ui.Row(c).Gap(gap).Children(func() {
				for j := range cols {
					if i+j < hi {
						f.nodeCard(g, rows[i+j], best.Name)
					} else {
						ui.Box(c).Grow(1).Basis(0)
					}
				}
			})
		}
	})
}
func (f *frame) nodeCard(g client.Group, n client.Node, best string) {
	c, p, s := f.c, f.p, f.s
	active := n.Name == g.Now && s.Mode != "direct"
	marked := slices.Contains(s.Favorites, n.Name)
	b := ui.ButtonBase(c.Key("node-"+n.Name)).Height(f.density(88, 72)).Grow(1).Basis(0).MinWidth(0).Radius(12).
		Padding(f.density(11, 6), f.density(14, 11)).Column().AlignItems(ui.Stretch).Justify(ui.Center).
		Gap(f.density(9, 5)).Label(n.Name).Cursor(ui.CursorPointer)
	f.cardStyle(b, active)
	b.Children(func() {
		ui.Row(c).Gap(f.density(10, 7)).AlignItems(ui.Center).Children(func() {
			f.flag(n.Name, 29)
			f.text(displayName(n.Name), 14, 500, p.ink).MinWidth(0).Tooltip(n.Name)
			if active {
				f.mark()
			}
			ui.Spacer(c)
			shape, col, hint := star, p.sub, "添加到常用"
			if marked {
				shape, col, hint = starOn, ui.Hex("#F4A31F"), "取消收藏"
			}
			starBtn := ui.ButtonBase(c.Key("star")).Size(28, 28).Radius(7).Cursor(ui.CursorPointer).Label(hint + " " + n.Name).Tooltip(hint).Disabled(f.busy())
			if starBtn.Hovered() {
				starBtn.Background(p.field)
			}
			starBtn.Children(func() { f.icon(shape, 17, col) }).OnClick(func() { f.dispatch(client.Action{Op: "favorite", Value: g.Name, Text: n.Name}) })
		})
		ui.Row(c).Gap(8).Height(24).AlignItems(ui.Center).Children(func() {
			f.text(n.Kind, 12, 400, p.muted).MinWidth(0)
			if n.Name == best && len(s.Testing) == 0 {
				f.text("推荐", 11.5, 500, p.blue).Shrink(0)
			} else {
				for _, k := range []string{"IEPL", "IPLC", "BGP"} {
					if strings.Contains(strings.ToUpper(n.Name), k) {
						f.tag(k, p.sub)
						break
					}
				}
			}
			ui.Spacer(c)
			delayBtn := ui.ButtonBase(c.Key("delay")).Height(24).Shrink(0).Gap(4).Padding(0, 8).Label("测速 " + n.Name).Cursor(ui.CursorPointer).Disabled(f.busy())
			switch {
			case s.Testing[n.Name]:
				delayBtn.Tooltip("正在测试此节点").Children(func() {
					f.icon(speed, 13, p.blue)
					f.text("测速中…", 11.5, 500, p.blue).Shrink(0)
				})
			case n.Delay == 0:
				delayBtn.Tooltip("点击测试延迟").Children(func() {
					f.icon(speed, 13, p.sub)
					f.text("测速", 11.5, 500, p.ink).Shrink(0)
				})
			default:
				delayBtn.Tooltip(f.delayTip(n)).Children(func() { f.lat(n) })
			}
			delayBtn.OnClick(func() { f.do("test", n.Name) })
		})
	}).OnClick(func() { f.choose(g, n) })
}
func (f *frame) tag(title string, col ui.Color) {
	ui.Row(f.c).AlignItems(ui.Center).Height(21).Padding(0, 8).Radius(6).Background(col.Alpha(.085)).Children(func() { f.text(title, 11.5, 500, col) })
}
func expiry(a client.Profile) string {
	if a.Expire <= 0 {
		return "未提供"
	}
	return time.Unix(a.Expire, 0).Format("2006-01-02")
}
func nodeCount(a client.Profile) string {
	if a.Nodes == 0 {
		return "动态节点集合"
	}
	return fmt.Sprintf("%d 个节点", a.Nodes)
}
func (f *frame) profileLabel(a client.Profile) {
	p, c := f.p, f.c
	kind, ic := "远程订阅", cloud
	if !a.Remote {
		kind, ic = "本地文件", folders
	}
	ui.Row(c).Gap(11).AlignItems(ui.Center).MinWidth(0).Children(func() {
		ui.Box(c).Size(36, 36).Shrink(0).Radius(11).Gradient(ui.Hex("#70CAFE"), ui.Hex("#2458D9"), 150).Center().Children(func() { f.icon(ic, 22, ui.Hex("#FFFFFF")) })
		ui.Column(c).Gap(4).MinWidth(0).Children(func() {
			f.text(a.Name, 15, 600, p.ink).Tooltip(a.Name)
			f.text(nodeCount(a)+" · "+kind, 12, 400, p.muted)
		})
	})
}
func (f *frame) usage(a client.Profile) {
	p, c := f.p, f.c
	if a.Total <= 0 {
		ui.Row(c).AlignItems(ui.Center).Height(28).Children(func() {
			f.text("流量配额", 12, 400, p.sub)
			ui.Spacer(c)
			f.text("未提供", 12, 400, p.muted)
		})
		f.line()
		return
	}
	ratio := float32(a.Used) / float32(a.Total)
	col := p.blue
	if ratio >= .9 {
		col = p.amber
	}
	if ratio >= 1 {
		col = p.red
	}
	ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
		f.text("已用", 12, 400, p.sub)
		f.text(bytesText(a.Used), 12, 600, p.ink)
		f.text("/ "+bytesText(a.Total), 12, 400, p.sub)
		ui.Spacer(c)
		f.text(fmt.Sprintf("%.1f%%", 100*ratio), 12, 500, col)
	})
	ui.Box(c).Height(8)
	ui.Box(c).Height(6).Background(p.field).Radius(3).Children(func() {
		if ratio > 0 {
			ui.Box(c).WidthPercent(min(100, ratio*100)).Height(6).Radius(3).Background(col)
		}
	})
}
func (f *frame) field(name, value string) {
	ui.Row(f.c).Height(f.density(46, 38)).AlignItems(ui.Center).Gap(12).Children(func() {
		f.text(name, 13, 400, f.p.sub).Shrink(0)
		ui.Spacer(f.c)
		f.text(value, 13, 400, f.p.ink).MinWidth(0).Tooltip(value)
	})
}
func (f *frame) profiles() {
	p, c, s := f.p, f.c, f.s
	busy := f.busy()
	ui.Row(c).AlignItems(ui.Center).Height(f.density(40, 36)).Gap(9).Children(func() {
		f.text(fmt.Sprintf("我的订阅  ·  %d", len(s.Profiles)), 15, 600, p.ink)
		ui.Spacer(c)
		if s.Online() {
			f.btn("stop-for-subs", "断开后管理", power, "normal", busy, f.Toggle)
		}
		if len(s.Profiles) > 0 {
			f.btn("refreshAll", "全部更新", reload, "normal", busy || s.Online(), func() { f.do("refreshAll", "") })
		}
		f.btn("import", "导入订阅", plus, "primary", busy, func() { f.open("import") })
	})
	if len(s.Profiles) == 0 {
		f.empty(folders, "还没有订阅", "点击导入订阅，或选择本地 YAML 配置。", "选择本地文件", f.openFile)
		return
	}
	a := s.ActiveProfile()
	for _, v := range s.Profiles {
		if v.ID == f.detail {
			a = v
		}
	}
	ui.Row(c).AlignItems(ui.Start).Shrink(0).Gap(f.gap).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(f.gap).Children(func() {
			for _, v := range s.Profiles {
				b := ui.ButtonBase(c.Key(v.ID)).Radius(11).Padding(f.density(17, 12), f.density(18, 14)).Column().AlignItems(ui.Stretch).Label(v.Name).Cursor(ui.CursorPointer)
				f.cardStyle(b, a.ID == v.ID)
				b.Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Box(c).Grow(1).MinWidth(0).Children(func() { f.profileLabel(v) })
						if v.ID == s.Active {
							f.icon(check, 14, p.blue)
							f.text("当前使用", 12, 500, p.blue).Shrink(0)
						} else {
							f.icon(right, 15, p.sub)
						}
					})
					ui.Box(c).Height(f.density(16, 10))
					f.usage(v)
				}).OnClick(func() { f.detail = v.ID })
			}
		})
		ui.Column(c).Width(max(304, (f.w-f.gap)*.455)).Gap(15).Shrink(0).Children(func() {
			f.panelBox().Padding(f.density(18, 13), f.density(19, 15)).Children(func() {
				active := a.ID == s.Active
				ui.Row(c).Height(32).AlignItems(ui.Center).Children(func() {
					f.text("订阅详情", 15, 600, p.ink)
					ui.Spacer(c)
					if active {
						f.tag("已启用", p.green)
					} else {
						f.tag("可用", p.sub)
					}
				})
				remain := "未提供"
				if a.Total > 0 {
					remain = bytesText(max(0, a.Total-a.Used))
				}
				f.field("订阅名称", a.Name)
				f.line()
				f.field("来源", a.Origin)
				f.line()
				f.field("节点数量", nodeCount(a))
				f.line()
				f.field("剩余流量", remain)
				f.line()
				f.field("到期时间", expiry(a))
				f.line()
				f.field("最近更新", a.Updated.Format("2006-01-02 15:04"))
				ui.Row(c).Gap(8).Padding(16, 0, 0, 0).Children(func() {
					if active {
						f.btn("show", "查看节点", nodes, "primary", false, func() { f.Navigate(1) })
					} else {
						f.btn("use", "使用此订阅", check, "primary", busy, func() { f.requestSwitch("active", a.ID) })
					}
					f.btn("update", "更新", reload, "normal", busy || s.Online(), func() { f.do("refresh", a.ID) })
					f.btn("remove", "移除", nil, "danger", busy || s.Online(), func() { f.remove = a.ID; f.open("remove") }).Padding(0, 8)
				})
			})
			hint := "更新前会校验配置，校验失败时继续保留原订阅。"
			if s.Online() {
				hint = "断开后可更新或移除订阅。切换订阅会重新连接。"
			}
			ui.Row(c).Radius(9).Background(p.field).Padding(12).Gap(8).Children(func() {
				f.icon(infoIcon, 16, p.blue)
				f.paragraph(hint, 12.5, p.sub).Grow(1).MinWidth(0)
			})
		})
	})
}

func (f *frame) connections() {
	c, p, s := f.c, f.p, f.s
	if !s.Online() {
		f.empty(chart, "未连接", "连接后可查看目标地址和出站节点。", "立即连接", f.Toggle)
		return
	}
	source := s.Connections
	if f.closed {
		source = s.Recent
	}
	if f.paused {
		source = f.frozen
	}
	ui.Row(c).AlignItems(ui.Center).Gap(10).Height(f.density(40, 36)).Children(func() {
		ui.Row(c).Grow(1).MinWidth(78).MaxWidth(198).Children(f.search)
		if f.grouping == "" {
			f.grouping = "不分组"
		}
		ui.Select(c.Key("group-connections"), &f.grouping, []string{"不分组", "按域名", "按应用", "按节点"}).Width(103).Height(32).Label("连接分组").OnChange(func() { f.pageNum = 0 })
		f.btn("recent", map[bool]string{true: "活动连接", false: "最近关闭"}[f.closed], nil, "ghost", false, func() { f.closed = !f.closed; f.paused = false; f.frozen = nil; f.pageNum = 0 }).Padding(0, 6)
		f.btn("pause", map[bool]string{true: "继续", false: "暂停"}[f.paused], nil, "ghost", false, func() {
			f.paused = !f.paused
			f.frozen = nil
			if f.paused {
				f.frozen = s.Connections
				if f.closed {
					f.frozen = s.Recent
				}
			}
		}).Padding(0, 6)
		if f.w > 760 {
			f.text(fmt.Sprintf("%d 个连接", len(source)), 13, 400, p.sub)
		}
		ui.Spacer(c)
		if !f.closed {
			f.btn("closeAll", "关闭全部", closeIcon, "normal", f.busy() || len(s.Connections) == 0, func() { f.do("closeAll", "") })
		}
	})
	rows := []client.Connection{}
	groupBy := func(v client.Connection) string {
		switch f.grouping {
		case "按域名":
			if d := v.Domain(); d != "" {
				return d
			}
			return v.IP
		case "按节点":
			return strings.SplitN(v.Exit, " ← ", 2)[0]
		case "按应用":
			return v.Process
		}
		return ""
	}
	counts := map[string]int{}
	for _, v := range source {
		if f.matches(v.Host + " " + v.Network + " " + v.Exit + " " + v.Rule + " " + v.IP + " " + v.Process) {
			counts[groupBy(v)]++
			rows = append(rows, v)
		}
	}
	if len(rows) == 0 && f.closed {
		f.empty(chart, "暂无匹配的记录", "仅显示本次连接期间观察到的最近 100 条已关闭连接。", "", nil)
		return
	}
	if len(rows) == 0 {
		f.empty(chart, "暂无匹配的连接", "应用流量通过 myclash 时，这里会显示目标和出口。", "", nil)
		return
	}
	if f.grouping != "不分组" {
		slices.SortStableFunc(rows, func(a, b client.Connection) int { return strings.Compare(groupBy(a), groupBy(b)) })
	}
	lo, hi := f.paginate(len(rows))
	f.panelBox().Clip().Children(func() {
		row := func(v client.Connection, header bool) {
			b := ui.Row(c.Key("connection-"+v.ID)).Height(f.density(48, 39)).Padding(0, 14).Gap(12).AlignItems(ui.Center)
			fg, weight := p.ink, 500
			if header {
				b.Height(f.density(42, 35)).Background(p.field)
				fg = p.sub
				weight = 400
			}
			b.Children(func() {
				if header {
					f.text(v.Host, 13, weight, fg).Grow(1.42).Basis(0).MinWidth(0)
				} else {
					ui.ButtonBase(c.Key("detail")).Grow(1.42).Basis(0).MinWidth(0).Height(32).Label("详情 " + v.Host).Cursor(ui.CursorPointer).Tooltip(v.Host).Children(func() { f.text(v.Host, 13, weight, p.blue).MinWidth(0) }).OnClick(func() { f.connection = v; f.open("connection") })
				}
				ui.Row(c).Width(66).Children(func() {
					if header {
						f.text("网络", 13, 400, p.sub)
					} else {
						f.tag(v.Network, p.sub)
					}
				})
				f.text(v.Exit, 13, 400, fg).Grow(1).Basis(0).MinWidth(0).Tooltip(v.Rule + "  " + v.Exit)
				d, u := bytesText(v.Download), bytesText(v.Upload)
				if header {
					d, u = "下载", "上传"
				}
				f.text(d, 13, 400, fg).Width(84)
				f.text(u, 13, 400, fg).Width(84)
				if header || f.closed {
					ui.Box(c).Width(30)
				} else {
					f.btn("关闭连接", "", closeIcon, "ghost", f.busy(), func() { f.do("close", v.ID) })
				}
			})
		}
		row(client.Connection{Host: "目标地址", Exit: "出口"}, true)
		for i, conn := range rows[lo:hi] {
			if key := groupBy(conn); f.grouping != "不分组" && (i == 0 || key != groupBy(rows[lo+i-1])) {
				title := key
				if title == "" {
					title = "未识别"
				}
				ui.Row(c).Height(31).Background(p.field).Padding(0, 14).AlignItems(ui.Center).Children(func() { f.text(fmt.Sprintf("%s · %d", title, counts[key]), 12, 500, p.sub) })
			}
			f.line()
			row(conn, false)
		}
	})
}
func (f *frame) event(v string) {
	c, p := f.c, f.p
	stamp, msg, _ := strings.Cut(v, "     ")
	kind, col := "内核", p.sub
	switch {
	case strings.Contains(msg, "失败") || strings.Contains(msg, "错误") || strings.Contains(msg, "无响应"):
		kind, col = "异常", p.red
	case strings.Contains(msg, "订阅") || strings.HasPrefix(msg, "已导入") || strings.HasPrefix(msg, "已更新"):
		kind = "订阅"
	case strings.Contains(msg, "连接") || strings.HasPrefix(msg, "已启动"):
		kind, col = "连接", p.green
	case strings.Contains(msg, "选择") || strings.Contains(msg, "模式") || strings.Contains(msg, "代理"):
		kind, col = "代理", p.blue
	}
	ui.Row(c).Gap(14).Padding(0, 15).Height(f.density(49, 39)).AlignItems(ui.Center).Children(func() {
		f.text(stamp, 12.5, 400, p.muted)
		f.tag(kind, col)
		f.text(msg, 13, 400, p.ink).Grow(1).MinWidth(0).Selectable().Tooltip(msg)
	})
}
func (f *frame) logs() {
	c, p, s := f.c, f.p, f.s
	ui.Row(c).Height(f.density(40, 36)).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Width(195).Children(f.search)
		f.text("仅保留本次运行的最近 100 条记录", 12, 400, p.muted)
		ui.Spacer(c)
		f.btn("clearLogs", "清空日志", closeIcon, "normal", f.busy() || len(s.Events) == 0, func() { f.unread = false; f.do("clearLogs", "") })
	})
	var events []string
	for _, v := range s.Events {
		if f.matches(v) {
			events = append(events, v)
		}
	}
	if len(events) == 0 {
		f.empty(list, "没有运行记录", "导入订阅、连接或切换节点后，这里会显示操作记录。", "", nil)
		return
	}
	f.panelBox().Children(func() {
		for i, v := range events {
			if i > 0 {
				f.line()
			}
			f.event(v)
		}
	})
}
