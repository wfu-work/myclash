package insight

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// Failover is local to a single subscription and one manual selector. Pool
// membership is explicit: refreshing a subscription never enrolls new exits.
type Failover struct {
	Enabled  bool     `json:"enabled"`
	Group    string   `json:"group"`
	Nodes    []string `json:"nodes,omitempty"`
	Interval int      `json:"interval"`
	Failures int      `json:"failures"`
	Cooldown int      `json:"cooldown"`
	Restore  bool     `json:"restore"`
}

const PoolLimit = 16

func Candidate(name, kind string) bool {
	if name == "" || name == "GLOBAL" {
		return false
	}
	for _, value := range []string{name, kind} {
		switch strings.ToLower(value) {
		case "direct", "reject", "reject-drop", "rejectdrop", "pass", "compatible", "dns", "selector", "select", "group", "urltest", "url-test", "loadbalance", "load-balance", "fallback", "relay", "策略组":
			return false
		}
	}
	return true
}

func (f Failover) Validate(available []string) error {
	if !f.Enabled {
		return nil
	}
	if f.Group == "" || len(f.Nodes) < 2 || len(f.Nodes) > PoolLimit {
		return errors.New("请在同一手动策略组内选择 2 至 16 个节点")
	}
	if !slices.Contains([]int{30, 60, 180, 300}, f.Interval) || !slices.Contains([]int{2, 3, 5}, f.Failures) || !slices.Contains([]int{60, 180, 300, 600}, f.Cooldown) {
		return errors.New("请检查检测间隔、连续失败次数和冷却时间")
	}
	for i, n := range f.Nodes {
		if !Candidate(n, "") || slices.Contains(f.Nodes[:i], n) || !slices.Contains(available, n) {
			return errors.New("节点重复或已不在当前策略组，请重新选择")
		}
	}
	return nil
}

type Watch struct {
	Checking   bool   `json:"checking"`
	Current    string `json:"current"`
	Primary    string `json:"primary"`
	Failed     int    `json:"failed"`
	Recovered  int    `json:"recovered"`
	CheckedAt  int64  `json:"checkedAt"`
	NextAt     int64  `json:"nextAt"`
	SwitchedAt int64  `json:"switchedAt"`
	Detail     string `json:"detail"`
	Event      string `json:"event"`
}

func (w Watch) Due(now time.Time) bool {
	return !w.Checking && (now.UnixMilli() >= w.NextAt || w.NextAt-now.UnixMilli() > 300000)
}

func (f Failover) Pool(available []string) []string {
	var pool []string
	for _, n := range f.Nodes {
		if slices.Contains(available, n) {
			pool = append(pool, n)
		}
	}
	return pool
}

func (f Failover) PauseReason(mode, current string, pool []string) string {
	if strings.EqualFold(mode, "direct") {
		return "直连模式下暂停检测"
	}
	if f.Group == "GLOBAL" && !strings.EqualFold(mode, "global") {
		return "切换到全局模式后开始检测"
	}
	if current == "" {
		return "未找到手动策略组，请检查节点池"
	}
	if len(pool) < 2 {
		return "可选节点不足，请编辑节点池"
	}
	if !slices.Contains(pool, current) {
		return "当前选择不在节点池内，已暂停"
	}
	return ""
}

func (w Watch) Wait(f Failover, reason string, now time.Time) Watch {
	return Watch{Detail: reason, NextAt: now.Add(time.Duration(f.Interval) * time.Second).UnixMilli(), Event: w.Event, SwitchedAt: w.SwitchedAt}
}

type Probe func(context.Context, string) int

// Check returns a proposed change only. The owner must re-check the live
// selector and cancellation before committing it. It never mutates choices.
func (w Watch) Check(ctx context.Context, f Failover, current string, pool []string, now time.Time, probe Probe) (Watch, string) {
	w.Checking = false
	if current != w.Current || w.Primary == "" {
		w = Watch{Current: current, Primary: current}
	}
	w.CheckedAt = now.UnixMilli()
	w.NextAt = now.Add(time.Duration(f.Interval) * time.Second).UnixMilli()
	cooling := w.SwitchedAt != 0 && now.UnixMilli()-w.SwitchedAt < int64(f.Cooldown)*1000
	ms := probe(ctx, current)
	if ms > 0 {
		w.Failed = 0
		w.Detail = fmt.Sprintf("%s · 正常 · %d ms", current, ms)
		if !cooling && f.Restore && current != w.Primary && slices.Contains(pool, w.Primary) && ctx.Err() == nil {
			if probe(ctx, w.Primary) > 0 {
				w.Recovered++
				if w.Recovered >= 2 {
					return w, w.Primary
				}
				w.Detail += " · 首选恢复 1/2"
			} else {
				w.Recovered = 0
			}
		}
		return w, ""
	}
	w.Recovered = 0
	w.Failed = min(w.Failed+1, f.Failures)
	w.Detail = fmt.Sprintf("%s · 连续失败 %d/%d", current, w.Failed, f.Failures)
	if cooling {
		w.Detail += " · 冷却中"
		return w, ""
	}
	if w.Failed < f.Failures || ctx.Err() != nil {
		return w, ""
	}
	// Only probe backups after a confirmed failure. Limit parallel requests
	// and resolve equal measurements in the configured pool order.
	delays := make([]int, len(pool))
	jobs := make(chan int, len(pool))
	for i, n := range pool {
		if n != current {
			jobs <- i
		}
	}
	close(jobs)
	var wg sync.WaitGroup
	for range min(3, len(pool)) {
		wg.Go(func() {
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				delays[i] = probe(ctx, pool[i])
			}
		})
	}
	wg.Wait()
	best := -1
	for i, d := range delays {
		if d > 0 && (best < 0 || d < delays[best]) {
			best = i
		}
	}
	if best < 0 || ctx.Err() != nil {
		w.Detail += " · 无可用备用节点，保留当前选择"
		return w, ""
	}
	return w, pool[best]
}

func (w Watch) Switched(f Failover, next string, now time.Time) Watch {
	reason := "连续检测失败"
	if w.Failed == 0 && next == w.Primary {
		reason = "首选节点连续两次恢复"
	}
	w.Event = fmt.Sprintf("%s · %s → %s", reason, w.Current, next)
	w.Detail = w.Event
	w.Current = next
	w.Failed, w.Recovered = 0, 0
	w.SwitchedAt = now.UnixMilli()
	w.NextAt = now.Add(time.Duration(f.Interval) * time.Second).UnixMilli()
	return w
}
