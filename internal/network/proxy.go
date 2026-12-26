// Package network confines host network mutations to explicitly chosen modes.
package network

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type command func(bin string, args ...string) (string, error)

func run(bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = []string{"LC_ALL=C", "LANG=C", "PATH=/usr/bin:/bin:/usr/sbin:/sbin"}
	b, e := cmd.Output()
	if e != nil || strings.Contains(string(b), "** Error") {
		return "", errors.New("系统网络设置操作失败，请检查权限")
	}
	return string(b), nil
}

type entry struct {
	Server, Port string
	Enabled      bool
}
type backup struct {
	Service, Port string
	Old           map[string]entry
	Disabling     map[string]bool `json:",omitempty"`
}
type Proxy struct {
	path string
	run  command
}

func New(dir string) *Proxy    { return &Proxy{filepath.Join(dir, "restore.json"), run} }
func (p *Proxy) Pending() bool { _, e := os.Stat(p.path); return e == nil }

func Adapter() (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New("此平台暂时仅支持本地代理")
	}
	return adapter(run)
}
func adapter(r command) (string, error) {
	s, e := r("/sbin/route", "-n", "get", "default")
	if e == nil {
		for line := range strings.SplitSeq(s, "\n") {
			f := strings.Fields(line)
			if len(f) == 2 && f[0] == "interface:" && !strings.HasPrefix(f[1], "utun") {
				return f[1], nil
			}
		}
	}
	return "", errors.New("未找到物理网络接口，请检查网络或断开其他 VPN")
}

const setup = "/usr/sbin/networksetup"

func (p *Proxy) service() (string, error) {
	device, e := adapter(p.run)
	if e != nil {
		return "", e
	}
	s, e := p.run(setup, "-listnetworkserviceorder")
	if e != nil {
		return "", e
	}
	last := ""
	for line := range strings.SplitSeq(s, "\n") {
		if strings.Contains(line, "Device: "+device+")") && last != "" {
			return last, nil
		}
		_, last, _ = strings.Cut(line, ") ")
	}
	return "", errors.New("无法识别当前网络服务，请使用本地代理")
}

func (p *Proxy) read(service, kind string) (entry, error) {
	s, e := p.run(setup, "-get"+kind, service)
	if e != nil {
		return entry{}, e
	}
	vals := map[string]string{}
	for line := range strings.SplitSeq(s, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if ok {
			vals[k] = strings.TrimSpace(v)
		}
	}
	if vals["Enabled"] != "Yes" && vals["Enabled"] != "No" {
		return entry{}, errors.New("无法确认系统代理状态")
	}
	if vals["Authenticated Proxy Enabled"] != "0" {
		return entry{}, errors.New("检测到带认证的系统代理，请改用本地代理")
	}
	return entry{vals["Server"], vals["Port"], vals["Enabled"] == "Yes"}, nil
}

var kinds = []string{"webproxy", "securewebproxy", "socksfirewallproxy"}

func (p *Proxy) Enable(port int) error {
	if p.Pending() {
		return errors.New("上次系统代理还未恢复，请先在设置中恢复")
	}
	svc, e := p.service()
	if e != nil {
		return e
	}
	for _, opt := range []string{"-getautoproxyurl", "-getproxyautodiscovery"} {
		out, e := p.run(setup, opt, svc)
		if e != nil {
			return e
		}
		if !strings.HasSuffix(strings.TrimSpace(out), "Enabled: No") && !strings.HasSuffix(strings.TrimSpace(out), "Auto Proxy Discovery: Off") {
			return errors.New("当前网络已启用自动代理，请改用本地代理")
		}
	}
	b := backup{Service: svc, Port: strconv.Itoa(port), Old: map[string]entry{}}
	for _, k := range kinds {
		val, e := p.read(svc, k)
		if e != nil {
			return e
		}
		if val.Enabled && val.Server == "127.0.0.1" && val.Port == b.Port {
			return errors.New("系统代理已指向该端口，请更换端口或关闭原代理")
		}
		b.Old[k] = val
	}
	if e = saveBackup(p.path, b, false); e != nil {
		return errors.New("无法备份系统代理，未修改设置")
	}
	for _, k := range kinds {
		_, e = p.run(setup, "-set"+k, svc, "127.0.0.1", b.Port)
		if e == nil {
			var got entry
			got, e = p.read(svc, k)
			if e == nil && got != (entry{"127.0.0.1", b.Port, true}) {
				e = errors.New("系统代理未生效")
			}
		}
		if e != nil {
			return errors.Join(e, p.Restore())
		}
	}
	return nil
}

// Restore only our entries or the exact intermediate state recorded below.
func (p *Proxy) Restore() error {
	raw, e := os.ReadFile(p.path)
	if os.IsNotExist(e) {
		return nil
	}
	var b backup
	if e != nil || json.Unmarshal(raw, &b) != nil || len(b.Old) != len(kinds) {
		return errors.New("系统代理备份损坏，请检查网络设置")
	}
	for _, k := range kinds {
		if _, ok := b.Old[k]; !ok {
			return errors.New("系统代理备份损坏，请检查网络设置")
		}
	}
	if b.Disabling == nil {
		b.Disabling = make(map[string]bool)
	}
	var failed []string
	for _, k := range kinds {
		cur, e := p.read(b.Service, k)
		old := b.Old[k]
		ours := cur == (entry{"127.0.0.1", b.Port, true})
		resume := b.Disabling[k] && !old.Enabled && cur == (entry{old.Server, old.Port, true})
		if e == nil && (ours || resume) {
			if !resume && old.Server != "" && old.Port != "" && old.Port != "0" {
				// Setting the old address also switches it on. Persist that
				// intermediate state before the write, even across restarts.
				if !old.Enabled {
					b.Disabling[k] = true
					e = saveBackup(p.path, b, true)
				}
				if e == nil {
					_, e = p.run(setup, "-set"+k, b.Service, old.Server, old.Port)
				}
			}
			if e == nil && !old.Enabled {
				_, e = p.run(setup, "-set"+k+"state", b.Service, "off")
			}
			if e == nil {
				var after entry
				after, e = p.read(b.Service, k)
				if after.Enabled != old.Enabled || (old.Enabled && after != old) {
					e = errors.New("restore")
				}
			}
		}
		if e != nil {
			failed = append(failed, k)
		} else if b.Disabling[k] {
			delete(b.Disabling, k)
			if saveBackup(p.path, b, true) != nil {
				failed = append(failed, k)
			}
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("系统代理恢复不完整，请检查 %s 后在设置中重试", b.Service)
	}
	return os.Remove(p.path)
}

// Fully persist the original settings before writing the first system entry.
func saveBackup(path string, b backup, update bool) error {
	var f *os.File
	var e error
	if update {
		f, e = os.CreateTemp(filepath.Dir(path), ".restore-*")
	} else {
		f, e = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	}
	if e != nil {
		return e
	}
	e = json.NewEncoder(f).Encode(b)
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e == nil && update {
		e = os.Rename(f.Name(), path)
	}
	if e != nil {
		os.Remove(f.Name())
	}
	return e
}
