package client

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"myclash/internal/insight"
	"myclash/internal/network"
)

const WaitingForTunnel = "正在等待 TUN 授权与网卡就绪"

var bundledCore func(string) (string, error)

// A single worker owns mutable state. Published snapshots are immutable.
type Snapshot struct {
	Scenes    []insight.SceneSummary
	Failover  insight.Failover
	Watch     insight.Watch
	Readings  map[string][]insight.Reading
	Round     int64
	Report    insight.Report
	Overrides insight.Overrides
	CanUndo   bool
	Recent    []Connection
	Settings
	Profiles  []Profile
	Favorites []string
	Groups    []Group
	Stats
	History                        []Sample
	Start                          time.Time
	Busy, Problem, Notice, Version string
	Revision                       uint64
	Events                         []string
	Testing                        map[string]bool
	Locked, Pending                bool
}

func (s Snapshot) ActiveProfile() Profile {
	for _, p := range s.Profiles {
		if p.ID == s.Active {
			return p
		}
	}
	return Profile{}
}
func (s Snapshot) Online() bool { return !s.Start.IsZero() }

type Action struct {
	Scene           *insight.SceneEdit
	Reconnect       bool
	Failover        *insight.Failover
	Overrides       *insight.Overrides
	Op, Value, Text string
	Num             int
}

type Service struct {
	returnScene            *insight.ReturnScene
	health                 <-chan checkResult
	cancelHealth           context.CancelFunc
	readings               map[string][]insight.Reading
	round                  int64
	readingProfile, target string
	ctx                    context.Context
	cancel                 context.CancelFunc
	complete               chan struct{}
	queue                  chan Action
	current                atomic.Pointer[Snapshot]
	notify                 func()
	mu                     sync.Mutex
	abort                  context.CancelFunc

	disk         store
	db           database
	state        Snapshot
	path         string
	proxy        *network.Proxy
	core         *core
	relay        <-chan struct{}
	sampled      time.Time
	misses       int
	retryAt      time.Time
	testing      map[string]bool
	delayProfile string
	delays       map[string]int
}

func New(dir, path string, key KeyFunc, notify func()) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Service{ctx: ctx, cancel: cancel, complete: make(chan struct{}), queue: make(chan Action, 8), notify: notify,
		disk: store{dir: dir, key: key}, path: path, proxy: network.New(dir)}
	s.current.Store(&Snapshot{Settings: Settings{FloatingCanvas: true, FontSize: DefaultFontSize}, Busy: "正在读取配置"})
	go s.loop()
	return s
}

func (s *Service) View() Snapshot {
	if p := s.current.Load(); p != nil {
		return *p
	}
	return Snapshot{}
}
func (s *Service) Dispatch(a Action) {
	if a.Op == "abort" {
		s.mu.Lock()
		if s.abort != nil {
			s.abort()
		}
		s.mu.Unlock()
		return
	}
	select {
	case s.queue <- a:
	default:
	}
}
func (s *Service) Close() { s.cancel(); <-s.complete }

func (s *Service) recordDelay(profileID, name string, d int) {
	if profileID == "" || name == "" || d == 0 {
		return
	}
	if s.delayProfile != profileID || s.delays == nil {
		s.delayProfile = profileID
		s.delays = map[string]int{}
	}
	s.delays[name] = d
}

func (s *Service) syncDelays(profileID string, groups []Group) {
	if profileID == "" {
		return
	}
	for _, g := range groups {
		for _, n := range g.Nodes {
			if n.Delay != 0 {
				s.recordDelay(profileID, n.Name, n.Delay)
			}
		}
	}
}

func (s *Service) publish() {
	if s.delayProfile != "" && s.delayProfile != s.db.Active {
		s.delayProfile = ""
		s.delays = nil
	}
	v := s.state
	v.Testing = maps.Clone(s.testing)
	v.Settings = s.db.Settings
	for _, a := range s.db.Accounts {
		v.Profiles = append(v.Profiles, a.Profile)
	}
	if i := s.index(s.db.Active); i >= 0 {
		acc := s.db.Accounts[i]
		v.Favorites = acc.Favorites
		v.Failover = acc.Failover
		v.Overrides = acc.Overrides
		v.CanUndo = acc.Previous != nil
		if !v.Online() {
			v.Groups = acc.offline(s.db.Mode)
		}
	}
	s.sceneList(&v)
	s.insights(&v)
	v.Pending = s.proxy.Pending() && !v.Online()
	s.current.Store(&v)
	if s.notify != nil {
		s.notify()
	}
}

func (s *Service) record(message string) {
	events := s.state.Events
	s.state.Events = append([]string{time.Now().Format("15:04:05") + "     " + message}, events[:min(99, len(events))]...)
}

func (s *Service) loop() {
	defer close(s.complete)
	if err := os.MkdirAll(s.disk.dir, 0700); err != nil {
		s.state.Locked = true
		s.state.Problem = "无法打开数据目录"
	} else {
		var e error
		s.db, e = s.disk.load()
		if e != nil {
			s.state.Locked = true
			s.state.Problem = e.Error()
		}
	}
	if s.proxy.Pending() && network.ScopeSupported("system") {
		if e := s.proxy.Restore(); e != nil {
			s.state.Problem = e.Error()
		} else {
			s.record("已恢复上次未关闭的系统代理")
		}
	}
	s.publish()
	timer := time.NewTicker(time.Second)
	defer timer.Stop()
	defer s.disconnect()
	for {
		var done <-chan struct{}
		if s.core != nil {
			done = s.core.done
		}
		select {
		case <-s.ctx.Done():
			return
		case <-done:
			s.lost("内核意外退出")
		case <-s.relay:
			s.lost("TUN 中继已退出")
		case result := <-s.health:
			s.finishCheck(result)
		case now := <-timer.C:
			if s.core != nil {
				s.poll()
				if s.core != nil {
					_ = s.startCheck(now, false)
				}
			} else if id := s.due(now); id != "" {
				s.retryAt = now.Add(time.Hour)
				s.execute(Action{Op: "refresh", Value: id})
			}
		case a := <-s.queue:
			if s.ctx.Err() != nil {
				return
			}
			s.execute(a)
		}
	}
}

// Refresh only the current remote profile while idle. A failure leaves the
// working revision intact and starts an hour of backoff.
func (s *Service) due(now time.Time) string {
	if s.state.Locked || !s.db.Daily || s.core != nil || now.Before(s.retryAt) {
		return ""
	}
	if n := s.index(s.db.Active); n >= 0 {
		p := s.db.Accounts[n]
		if p.Remote && now.Sub(p.Updated) >= 24*time.Hour {
			return p.ID
		}
	}
	return ""
}

func (s *Service) lost(msg string) {
	e := s.disconnect()
	if e != nil {
		msg += "，" + e.Error()
	}
	s.state.Problem = msg
	s.state.Notice = ""
	s.record(msg)
	s.publish()
}

func (s *Service) poll() {
	ctx, cancel := context.WithTimeout(s.ctx, 1800*time.Millisecond)
	defer cancel()
	stats, e := s.core.stats(ctx)
	if e != nil {
		s.misses++
		if s.misses >= 3 {
			s.lost("内核连续无响应，已断开")
		}
		return
	}
	s.misses = 0
	now := time.Now()
	seconds := now.Sub(s.sampled).Seconds()
	if seconds > 0 {
		h := s.state.History
		// Keep real sample times across sleep, slow polls and cancellations.
		s.state.History = append(slices.Clone(h[max(0, len(h)-299):]), Sample{
			At: now, Up: max(0, int64(float64(stats.Upload-s.state.Upload)/seconds)),
			Down: max(0, int64(float64(stats.Download-s.state.Download)/seconds)),
		})
	}
	s.connections(&stats, now)
	s.state.Stats = stats
	s.sampled = now
	if now.Unix()%5 == 0 {
		if groups, e := s.core.groups(ctx, s.db.Mode); e == nil {
			s.state.Groups = groups
		}
	}
	s.publish()
}

func (s *Service) dir(id string) string { return filepath.Join(s.disk.dir, "core", id) }
func (s *Service) index(id string) int {
	return slices.IndexFunc(s.db.Accounts, func(a account) bool { return a.ID == id })
}
func (s *Service) execute(a Action) {
	if s.state.Locked && a.Op != "restore" {
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.mu.Lock()
	s.abort = cancel
	s.mu.Unlock()
	defer func() { cancel(); s.mu.Lock(); s.abort = nil; s.mu.Unlock() }()
	s.state.Problem = ""
	s.state.Notice = ""
	s.state.Busy = map[string]string{"diagnose": "正在检测网络", "connect": "正在连接", "stop": "正在断开", "import": "下载并校验订阅", "file": "正在校验配置", "switch": "正在切换并重新连接", "refreshAll": "正在更新订阅", "refresh": "正在更新订阅", "test": "正在测速", "batch": "正在测速"}[a.Op]
	if a.Op == "scene" && a.Scene != nil && a.Scene.Op == "apply" {
		s.state.Busy = "正在校验并应用场景"
	}
	if s.state.Busy == "" {
		s.state.Busy = "正在处理"
	}
	s.publish()
	message, e := s.act(ctx, a)
	if ctx.Err() != nil && e != nil {
		e = errors.New("操作已取消")
	}
	if e != nil {
		s.state.Problem = e.Error()
		s.record(e.Error())
	} else if message != "" {
		s.state.Notice = message
		s.record(message)
	}
	s.state.Busy = ""
	s.state.Revision++
	s.publish()
}

func (s *Service) save(d database) error {
	if e := s.disk.save(d); e != nil {
		return e
	}
	s.db = d
	return nil
}
func (s *Service) act(ctx context.Context, a Action) (string, error) {
	needsTestCore := s.core == nil && (a.Op == "test" || a.Op == "batch")
	if bundledCore != nil && (a.Op == "connect" || (a.Op == "scene" && a.Scene != nil && a.Scene.Op == "apply" && s.core != nil) || a.Op == "file" || a.Op == "import" || a.Op == "refresh" || a.Op == "overrides" || a.Op == "undoOverrides" || needsTestCore) {
		path, e := bundledCore(s.disk.dir)
		if e != nil {
			return "", errors.New("内核解压或校验失败，请检查安装包和磁盘权限")
		}
		s.path = path
	}
	d := s.db
	d.Accounts = slices.Clone(d.Accounts)
	idx := s.index(a.Value)
	if s.core != nil {
		switch a.Op {
		case "active", "refresh", "refreshAll", "remove", "connect", "port", "scope", "restore":
			return "", errors.New("请先断开当前连接")
		}
	}
	switch a.Op {
	case "scene":
		return s.sceneAction(ctx, d, a)
	case "failover":
		return s.configureFailover(d, a)
	case "checkFailover":
		if d.Active != a.Value {
			return "", errors.New("订阅已变更")
		}
		return "", s.startCheck(time.Now(), true)
	case "overrides", "undoOverrides":
		return s.updateOverrides(ctx, d, a)
	case "diagnose":
		s.cancelCheck(false)
		return s.diagnose(ctx, a.Value)
	case "delayURL":
		u, err := insight.URL(insight.Target(strings.TrimSpace(a.Value)))
		if err != nil {
			return "", err
		}
		s.cancelCheck(true)
		d.DelayURL = u
		s.delays = nil
	case "switch":
		// Only used after an explicit reconnect confirmation from the user.
		if s.core == nil || (a.Text != "scope" && a.Text != "active") {
			return "", errors.New("当前连接已改变，请重试")
		}
		if err := s.disconnect(); err != nil {
			return "", err
		}
		s.publish()
		if _, err := s.act(ctx, Action{Op: a.Text, Value: a.Value}); err != nil {
			return "", err
		}
		return s.act(ctx, Action{Op: "connect"})
	case "clearLogs":
		s.state.Events = nil
		return "", nil
	case "favorite", "choose":
		return s.nodeAction(ctx, a, d)
	case "refreshAll":
		return s.refreshAll(ctx)
	case "connect":
		return s.connect(ctx)
	case "stop":
		return "已断开连接", s.disconnect()
	case "restore":
		return "已恢复系统代理", s.proxy.Restore()
	case "floatingCanvas":
		d.FloatingCanvas = a.Value == "on"
	case "density":
		if a.Value != "comfortable" && a.Value != "compact" {
			return "", errors.New("界面密度无效")
		}
		d.CompactDensity = a.Value == "compact"
	case "fontSize":
		d.FontSize = ClampFontSize(a.Num)
	case "uiFont":
		d.UIFont = strings.TrimSpace(a.Value)
	case "sidebar":
		d.CompactSidebar = a.Value == "compact"
	case "chartRange":
		d.LongChart = a.Value == "long"
	case "reduceMotion":
		d.ReduceMotion = a.Value == "on"
	case "daily":
		d.Daily = a.Value == "on"
	case "theme":
		d.Theme = a.Value
	case "port":
		if a.Num < 1024 || a.Num > 65535 {
			return "", errors.New("端口应为 1024 至 65535 之间的整数")
		}
		d.Port = a.Num
	case "scope":
		if a.Value != "local" && a.Value != "system" && a.Value != "tun" {
			return "", errors.New("未知的代理范围")
		}
		if a.Value == "tun" && !network.TunnelSupported() {
			return "", errors.New("当前平台不支持 TUN")
		}
		if !network.ScopeSupported(a.Value) {
			return "", errors.New("当前平台仅支持本地代理")
		}
		d.Scope = a.Value
	case "mode":
		if a.Value != "rule" && a.Value != "global" && a.Value != "direct" {
			return "", errors.New("路由模式无效")
		}
		s.cancelCheck(true)
		d.Mode = a.Value
		if s.core != nil {
			if e := s.core.mode(ctx, d.Mode); e != nil {
				return "", e
			}
			if e := s.save(d); e != nil {
				_ = s.core.mode(ctx, s.db.Mode)
				return "", e
			}
			if groups, err := s.core.groups(ctx, d.Mode); err == nil {
				s.state.Groups = groups
			}
			return "路由模式已切换", nil
		}
	case "active":
		if idx < 0 {
			return "", errors.New("订阅不存在")
		}
		d.Active = a.Value
	case "remove":
		if idx < 0 {
			return "", errors.New("订阅不存在")
		}
		if s.delayProfile == a.Value {
			s.delayProfile = ""
			s.delays = nil
		}
		d.Accounts = slices.Delete(d.Accounts, idx, idx+1)
		if d.Active == a.Value {
			d.Active = ""
			if len(d.Accounts) > 0 {
				d.Active = d.Accounts[0].ID
			}
		}
		if e := s.save(d); e != nil {
			return "", e
		}
		if s.returnScene != nil && s.returnScene.ProfileID == a.Value {
			s.returnScene = nil
		}
		if e := os.RemoveAll(s.dir(a.Value)); e != nil {
			return "", errors.New("已移除订阅，但清理内核缓存失败")
		}
		return "已移除订阅", nil
	case "file", "import", "refresh":
		local := a.Op == "file"
		src := a.Value
		if a.Op == "refresh" {
			if idx < 0 {
				return "", errors.New("订阅不存在")
			}
			local = !d.Accounts[idx].Remote
			src = d.Accounts[idx].Source
		} else {
			for _, existing := range d.Accounts {
				if src == existing.Source {
					return "", errors.New("此配置已导入，可在订阅列表中更新")
				}
			}
		}
		acc, e := readProfile(ctx, src, local, http.DefaultTransport)
		if e != nil {
			return "", e
		}
		if a.Text != "" {
			acc.Name = a.Text
		}
		if a.Op == "refresh" {
			old := d.Accounts[idx]
			acc.Scenes = old.Scenes
			acc.Failover = old.Failover
			acc.Overrides, acc.Previous = old.Overrides, old.Previous
			acc.Choices = old.Choices
			acc.Favorites = old.Favorites
			acc.Name = old.Name
		}
		// Validate each revision in its own directory. A failed update cannot
		// overwrite the active revision's provider caches.
		if a.Op == "import" {
			s.state.Busy = "正在校验配置"
			s.publish()
		}
		dir := s.dir(acc.ID)
		if e = validate(ctx, s.path, dir, &acc); e != nil {
			os.RemoveAll(dir)
			return "", e
		}
		msg := "已导入 " + acc.Name
		if a.Op == "refresh" {
			if s.delayProfile == a.Value {
				s.delayProfile = ""
				s.delays = nil
			}
			d.Accounts[idx] = acc
			if d.Active == a.Value {
				d.Active = acc.ID
			}
			msg = "已更新 " + acc.Name
		} else {
			d.Accounts = append(d.Accounts, acc)
			if s.core == nil {
				d.Active = acc.ID
			}
		}
		if e = s.save(d); e != nil {
			os.RemoveAll(dir)
			return "", e
		}
		if a.Op == "refresh" {
			if s.returnScene != nil && s.returnScene.ProfileID == a.Value {
				s.returnScene.ProfileID = acc.ID
			}
			os.RemoveAll(s.dir(a.Value))
		}
		return msg, nil
	case "closeAll", "close":
		if s.core == nil {
			return "", errors.New("请先连接")
		}
		if a.Op == "closeAll" {
			e := s.core.request(ctx, "DELETE", "/connections", nil, nil)
			if e == nil {
				// A manual close must not insert an extra traffic sample.
				if st, err := s.core.stats(ctx); err == nil {
					s.connections(&st, time.Now())
					s.state.Connections = st.Connections
				}
			}
			return "已关闭全部连接", e
		}
		e := s.core.request(ctx, "DELETE", "/connections/"+url.PathEscape(a.Value), nil, nil)
		if e == nil {
			// A manual close must not insert an extra traffic sample.
			if st, err := s.core.stats(ctx); err == nil {
				s.connections(&st, time.Now())
				s.state.Connections = st.Connections
			}
		}
		return "连接已关闭", e
	case "test", "batch":
		s.cancelCheck(false)
		return s.withTestCore(ctx, func(c *core, groups []Group) (string, error) {
			if a.Op == "batch" {
				return s.batchOn(ctx, c, groups, a.Value)
			}
			s.testing = map[string]bool{a.Value: true}
			s.publish()
			defer func() {
				s.testing = nil
			}()
			var delay int
			var err error
			if isSubGroupNode(groups, Node{Name: a.Value}) {
				delay, err = c.testGroupAt(ctx, a.Value, insight.Target(d.DelayURL))
			} else {
				delay, err = c.testAt(ctx, a.Value, insight.Target(d.DelayURL))
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", ctxErr
			}
			s.measured(a.Value, delay)
			if refreshed, gErr := c.groups(ctx, d.Mode); gErr == nil {
				refreshed = deriveSubGroupDelays(applyNodeDelay(refreshed, a.Value, delay))
				if s.core == c {
					s.state.Groups = refreshed
				}
				s.syncDelays(s.db.Active, refreshed)
			} else if s.core == c {
				s.state.Groups = deriveSubGroupDelays(applyNodeDelay(s.state.Groups, a.Value, delay))
			}
			return fmt.Sprintf("延迟 %d ms", delay), err
		})
	default:
		return "", errors.New("不支持的操作")
	}
	return "", s.save(d)
}

func (s *Service) connect(ctx context.Context) (string, error) {
	idx := s.index(s.db.Active)
	if idx < 0 {
		return "", errors.New("请先导入订阅")
	}
	if s.proxy.Pending() {
		return "", errors.New("请先在设置中恢复上次的系统代理")
	}
	acc := s.db.Accounts[idx]
	var iface string
	var ownTun bool
	var e error
	if !network.ScopeSupported(s.db.Scope) {
		return "", errors.New("当前平台不支持已选择的代理范围，请切换至本地端口")
	}
	if s.db.Scope == "tun" {
		if runtime.GOOS == "windows" && bundledCore == nil {
			return "", errors.New("Windows TUN 需要内置内核，请使用配套安装包")
		}
		ownTun = true
		iface, e = network.TunnelAdapter()
		if e != nil {
			return "", e
		}
	} else {
		iface = network.BypassAdapter()
	}
	c, e := startCore(ctx, s.path, s.dir(acc.ID), acc, s.db.Settings, iface, ownTun)
	if e != nil {
		return "", e
	}
	s.core = c
	defer func() {
		if !s.state.Online() {
			s.disconnect()
		}
	}()
	groups, e := c.applySelections(ctx, acc, s.db.Mode)
	if e != nil {
		return "", e
	}
	var v struct{ Version string }
	if e = c.request(ctx, "GET", "/version", nil, &v); e != nil {
		return "", e
	}
	switch s.db.Scope {
	case "system":
		if e = s.proxy.Enable(s.db.Port); e != nil {
			return "", e
		}
	case "tun":
		s.state.Busy = WaitingForTunnel
		s.publish()
		s.relay, e = network.StartTunnel(ctx, s.path, s.db.Port, c.cmd.Process.Pid)
		if e != nil {
			return "", e
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	select {
	case <-s.relay:
		return "", errors.New("TUN 中继在连接过程中退出")
	case <-c.done:
		return "", errors.New("内核在连接过程中退出")
	default:
	}
	s.state.Groups = groups
	s.syncDelays(acc.ID, groups)
	s.state.Start = time.Now()
	s.sampled = s.state.Start
	s.state.Version = v.Version
	s.misses = 0
	return "已启动 " + acc.Name, nil
}

func (s *Service) withTestCore(ctx context.Context, fn func(*core, []Group) (string, error)) (string, error) {
	if s.core != nil {
		return fn(s.core, s.state.Groups)
	}
	idx := s.index(s.db.Active)
	if idx < 0 {
		return "", errors.New("请先导入订阅")
	}
	acc := s.db.Accounts[idx]
	tmpCfg := s.db.Settings
	tmpCfg.Scope = "local"
	tmpCfg.Port = 0
	c, e := startCore(ctx, s.path, s.dir(acc.ID), acc, tmpCfg, network.BypassAdapter(), false)
	if e != nil {
		return "", e
	}
	defer c.stop()
	groups, e := c.applySelections(ctx, acc, s.db.Mode)
	if e != nil {
		return "", e
	}
	return fn(c, groups)
}
func (s *Service) disconnect() error {
	s.cancelCheck(true)
	if s.core == nil {
		return nil
	}
	var e error
	if s.db.Scope == "system" {
		e = s.proxy.Restore()
	}
	s.core.stop()
	if s.relay != nil {
		select {
		case <-s.relay:
		case <-time.After(3 * time.Second):
			e = errors.New("中继尚未退出，请检查 TUN 状态")
		}
	}
	s.core = nil
	s.relay = nil
	s.state.Start = time.Time{}
	s.state.History = nil
	s.state.Recent = nil
	s.state.Report = insight.Report{}
	s.state.Stats = Stats{}
	s.state.Groups = nil
	s.state.Version = ""
	return e
}
