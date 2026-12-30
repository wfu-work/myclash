package network

import (
	"errors"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type Proxy = internetProxy

func New(dir string) *Proxy { return &Proxy{filepath.Join(dir, "restore.json"), winInet{}} }

var (
	wininetDLL  = windows.NewLazySystemDLL("wininet.dll")
	queryOption = wininetDLL.NewProc("InternetQueryOptionW")
	setOption   = wininetDLL.NewProc("InternetSetOptionW")
	globalFree  = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")
)

const (
	perConnection        = 75
	connFlags            = 1
	connServer           = 2
	connFlagsUI          = 10
	settingsChanged      = 39
	proxySettingsChanged = 95
	refresh              = 37
)

// INTERNET_PER_CONN_OPTION_LISTW, with a nil connection for the user's LAN.
// The union in INTERNET_PER_CONN_OPTIONW is 8 bytes (FILETIME/LPWSTR).
type connOption struct {
	id    uint32
	_     uint32
	value uint64
}
type connList struct {
	size          uint32
	connection    *uint16
	count, failed uint32
	first         *connOption
}

func options(o *[2]connOption) connList {
	return connList{size: uint32(unsafe.Sizeof(connList{})), count: 2, first: &o[0]}
}

type winInet struct{}

func (winInet) read() (internetConfig, error) {
	for _, key := range []uint32{connFlagsUI, connFlags} {
		o := [2]connOption{{id: key}, {id: connServer}}
		list := options(&o)
		size := list.size
		ok, _, _ := queryOption.Call(0, perConnection, uintptr(unsafe.Pointer(&list)), uintptr(unsafe.Pointer(&size)))
		str := *(**uint16)(unsafe.Pointer(&o[1].value))
		var server string
		if str != nil {
			if ok != 0 {
				server = windows.UTF16PtrToString(str)
			}
			globalFree.Call(uintptr(unsafe.Pointer(str)))
		}
		if ok != 0 {
			return internetConfig{uint32(o[0].value), server}, nil
		}
	}
	return internetConfig{}, errors.New("无法读取当前用户的 Windows 系统代理")
}
func (winInet) write(c internetConfig) error {
	server, err := windows.UTF16PtrFromString(c.Server)
	if err != nil {
		return errors.New("系统代理地址无效")
	}
	o := [2]connOption{{id: connFlags, value: uint64(c.Flags)}, {id: connServer, value: uint64(uintptr(unsafe.Pointer(server)))}}
	l := options(&o)
	ok, _, _ := setOption.Call(0, perConnection, uintptr(unsafe.Pointer(&l)), uintptr(l.size))
	runtime.KeepAlive(server)
	if ok == 0 {
		return errors.New("无法修改 Windows 系统代理，请检查网络策略")
	}
	// Notify all WinINet users, including older implementations which
	// support SETTINGS_CHANGED but not PROXY_SETTINGS_CHANGED.
	changed, _, _ := setOption.Call(0, settingsChanged, 0, 0)
	proxyChanged, _, _ := setOption.Call(0, proxySettingsChanged, 0, 0)
	if changed == 0 && proxyChanged == 0 {
		return errors.New("无法通知 Windows 更新系统代理")
	}
	// Some compatibility layers only accept REFRESH on a session handle.
	// The caller still reads back the global settings before reporting success.
	const incorrectHandleType = syscall.Errno(12018)
	if ok, _, e := setOption.Call(0, refresh, 0, 0); ok == 0 && !errors.Is(e, incorrectHandleType) {
		return errors.New("Windows 代理设置刷新失败")
	}
	return nil
}
