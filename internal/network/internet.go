package network

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Only change the WinINet fields we own. Proxy bypasses and PAC URLs remain
// untouched. FLAGS_UI preserves the user's auto-detect preference across WPAD.
const (
	direct     = 1
	manual     = 2
	autoURL    = 4
	autoDetect = 8
)

type internetConfig struct {
	Flags  uint32
	Server string
}
type internetAPI interface {
	read() (internetConfig, error)
	write(internetConfig) error
}
type internetProxy struct {
	path string
	api  internetAPI
}
type internetBackup struct {
	Port     int
	Original *internetConfig
}

func (b internetBackup) applied() internetConfig {
	return internetConfig{direct | manual, fmt.Sprintf("127.0.0.1:%d", b.Port)}
}
func (p *internetProxy) Pending() bool {
	_, err := os.Stat(p.path)
	return !os.IsNotExist(err)
}

func (p *internetProxy) Enable(port int) error {
	if port < 1024 || port > 65535 {
		return errors.New("系统代理端口无效")
	}
	if p.Pending() {
		return errors.New("上次系统代理还未恢复，请先在设置中恢复")
	}
	old, err := p.api.read()
	if err != nil {
		return err
	}
	if old.Flags&autoURL != 0 {
		return errors.New("当前已启用 PAC 自动配置脚本，请关闭脚本或使用本地代理")
	}
	if old.Flags & ^uint32(direct|manual|autoDetect) != 0 || strings.Contains(old.Server, "@") {
		return errors.New("当前系统代理配置无法安全备份，请使用本地代理")
	}
	b := internetBackup{port, &old}
	target := b.applied()
	if old.Flags&manual != 0 && old.Server == target.Server {
		return errors.New("系统代理已指向该端口，请更换端口或关闭原代理")
	}
	if err = saveBackup(p.path, b, false); err != nil {
		return errors.New("无法备份系统代理，未修改设置")
	}
	if err = p.setAndCheck(target); err != nil {
		return errors.Join(err, p.Restore())
	}
	return nil
}

func (p *internetProxy) setAndCheck(want internetConfig) error {
	if err := p.api.write(want); err != nil {
		return err
	}
	got, err := p.api.read()
	if err != nil {
		return err
	}
	if got != want {
		return errors.New("Windows 未应用代理设置，请检查网络策略")
	}
	return nil
}

func (p *internetProxy) Restore() error {
	raw, err := os.ReadFile(p.path)
	if os.IsNotExist(err) {
		return nil
	}
	var b internetBackup
	if err != nil || json.Unmarshal(raw, &b) != nil || b.Port < 1024 || b.Port > 65535 || b.Original == nil || b.Original.Flags & ^uint32(direct|manual|autoDetect) != 0 {
		return errors.New("系统代理备份损坏，请检查 Windows 代理设置")
	}
	cur, err := p.api.read()
	if err != nil {
		return err
	}
	// If another app or the user has changed the setting, relinquish ownership.
	if cur == b.applied() {
		if err = p.setAndCheck(*b.Original); err != nil {
			return fmt.Errorf("系统代理恢复失败，请在诊断与恢复中重试（%w）", err)
		}
	}
	return os.Remove(p.path)
}
