package client

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

const (
	DefaultFontSize = 14
	MinFontSize     = 11
	MaxFontSize     = 18
)

func ClampFontSize(size int) int {
	if size <= 0 {
		return DefaultFontSize
	}
	return min(MaxFontSize, max(MinFontSize, size))
}

type Settings struct {
	DelayURL                                string
	Daily                                   bool
	FloatingCanvas, CompactDensity          bool
	CompactSidebar, LongChart, ReduceMotion bool
	FontSize                                int
	UIFont                                  string
	Port                                    int
	Scope, Mode, Theme, Active              string
}

type database struct {
	Settings
	Accounts []account
}

type KeyFunc func(create bool) ([]byte, error)

type store struct {
	dir  string
	key  KeyFunc
	aead cipher.AEAD
}

func (s *store) unlock(create bool) error {
	if s.aead != nil {
		return nil
	}
	key, e := s.key(create)
	if e != nil {
		return errors.New("无法访问系统钥匙串，请解锁后重试")
	}
	b, e := aes.NewCipher(key)
	if e != nil {
		return errors.New("本地密钥无效")
	}
	s.aead, e = cipher.NewGCMWithRandomNonce(b)
	return e
}

func (s *store) load() (database, error) {
	// Decode over the defaults: older profiles lack FloatingCanvas, while
	// an explicit false in a newer profile must survive a restart.
	d := database{Settings: Settings{
		Port: 7890, Scope: "local", Mode: "rule", Theme: "auto",
		FloatingCanvas: true, FontSize: DefaultFontSize,
	}}
	if runtime.GOOS == "darwin" {
		d.Scope = "system"
	}
	b, e := os.ReadFile(filepath.Join(s.dir, "profiles.bin"))
	if errors.Is(e, os.ErrNotExist) {
		return d, nil
	}
	if e != nil {
		return d, errors.New("无法读取配置库")
	}
	if e = s.unlock(false); e != nil {
		return d, e
	}
	plain, e := s.aead.Open(nil, nil, b, nil)
	if e != nil || json.Unmarshal(plain, &d) != nil {
		return database{}, errors.New("无法解密配置库，已停止写入以保护原数据")
	}
	d.FontSize = ClampFontSize(d.FontSize)
	for i := range d.Accounts {
		d.Accounts[i].indexNodes()
	}
	return d, nil
}
func (s *store) save(d database) error {
	if e := s.unlock(true); e != nil {
		return e
	}
	b, e := json.Marshal(d)
	if e != nil {
		return e
	}
	tmp, e := os.CreateTemp(s.dir, ".profiles-*")
	if e != nil {
		return errors.New("无法创建本地配置库")
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(s.aead.Seal(nil, nil, b, nil))
	if e == nil {
		e = tmp.Sync()
	}
	if closeErr := tmp.Close(); e == nil {
		e = closeErr
	}
	if e == nil {
		e = os.Rename(tmp.Name(), filepath.Join(s.dir, "profiles.bin"))
	}
	if e != nil {
		return errors.New("保存配置失败，请检查磁盘空间和访问权限")
	}
	return nil
}
