package network

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TunnelSupported() bool { return runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64" }
func BypassAdapter() string { return "" }

// Ask IP Helper for the actual outbound interface, without sending a packet.
func routeInterface(ip [4]byte) (int, error) {
	var index uint32
	err := windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: ip}, &index)
	return int(index), err
}
func TunnelAdapter() (string, error) {
	if !TunnelSupported() {
		return "", errors.New("当前 Windows 架构不支持 TUN")
	}
	if tunPresent() {
		return "", errors.New("检测到已有 TUN，请先关闭其他 VPN 的虚拟网卡")
	}
	if _, err := net.InterfaceByName(tunDevice); err == nil {
		return "", errors.New("myclash 虚拟网卡已存在，请等待上次连接退出")
	}
	index, err := routeInterface([4]byte{1, 1, 1, 1})
	if err != nil {
		return "", errors.New("未找到 IPv4 出口，请检查网络")
	}
	nic, err := net.InterfaceByIndex(index)
	if err != nil || nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 {
		return "", errors.New("未找到可用的网络接口，请检查网络")
	}
	return nic.Name, nil
}
func tunnelReady() bool {
	nic, err := net.InterfaceByName(tunDevice)
	if err != nil || nic.Flags&net.FlagUp == 0 {
		return false
	}
	addrs, err := nic.Addrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if ip, _, _ := net.ParseCIDR(a.String()); ip.Equal(net.IPv4(198, 18, 0, 1)) {
			for _, dst := range [][4]byte{{1, 1, 1, 1}, {208, 67, 222, 222}} {
				if index, e := routeInterface(dst); e != nil || index != nic.Index {
					return false
				}
			}
			return true
		}
	}
	return false
}

// SHELLEXECUTEINFOW for the two 64-bit Windows targets.
type shellExecuteInfo struct {
	Size, Mask                        uint32
	Window                            windows.Handle
	Verb, File, Parameters, Directory *uint16
	Show                              int32
	Instance                          windows.Handle
	IDList, Class, ClassKey           uintptr
	HotKey                            uint32
	Icon, Process                     windows.Handle
}

func startElevated(args string) (windows.Handle, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return 0, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil {
		defer windows.CoUninitialize()
	}
	// Keep the process handle and wait for launch to complete on this thread.
	const noCloseProcess = 0x40
	const noAsync = 0x100
	const noErrorUI = 0x400
	info := shellExecuteInfo{Mask: noCloseProcess | noAsync | noErrorUI, Show: windows.SW_HIDE}
	info.Size = uint32(unsafe.Sizeof(info))
	info.Verb, _ = windows.UTF16PtrFromString("runas")
	info.File, _ = windows.UTF16PtrFromString(exe)
	info.Directory, _ = windows.UTF16PtrFromString(dir)
	info.Parameters, _ = windows.UTF16PtrFromString(args)
	proc := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	ok, _, e := proc.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 || info.Process == 0 {
		if errors.Is(e, windows.ERROR_CANCELLED) {
			return 0, errors.New("已取消 TUN 管理员授权")
		}
		return 0, errors.New("无法请求 TUN 管理员权限，请检查 Windows 安全策略")
	}
	return info.Process, nil
}

func workerTime(h windows.Handle) (uint64, error) {
	var created, exit, kernel, user windows.Filetime
	err := windows.GetProcessTimes(h, &created, &exit, &kernel, &user)
	return uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime), err
}

func StartTunnel(ctx context.Context, _ string, port, pid int) (<-chan struct{}, error) {
	if _, err := TunnelAdapter(); err != nil {
		return nil, err
	}
	worker, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return nil, errors.New("内核监护进程已退出")
	}
	created, err := workerTime(worker)
	windows.CloseHandle(worker)
	if err != nil {
		return nil, errors.New("无法确认内核监护进程身份")
	}
	// Only numbers cross the UAC boundary. If cancelled during the prompt,
	// the worker exits and the delayed helper will reject its stale identity.
	args := fmt.Sprintf("%s %d %d %d", TunnelWorkerFlag, pid, created, port)
	done := make(chan struct{})
	launched := make(chan error, 1)
	var code uint32
	go func() {
		defer close(done)
		h, err := startElevated(args)
		launched <- err
		if err != nil {
			return
		}
		defer windows.CloseHandle(h)
		windows.WaitForSingleObject(h, windows.INFINITE)
		windows.GetExitCodeProcess(h, &code)
	}()
	timeout := time.NewTimer(90 * time.Second)
	defer timeout.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timeout.C:
		return nil, errors.New("TUN 授权超时")
	case err := <-launched:
		if err != nil {
			return nil, err
		}
	}
	timeout.Reset(30 * time.Second)
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return done, ctx.Err()
		case <-timeout.C:
			return done, errors.New("未检测到 myclash 虚拟网卡和路由，请检查 Wintun 或关闭其他 VPN")
		case <-done:
			switch code {
			case relayAccess:
				return nil, errors.New("TUN 授权或监护进程校验失败")
			case relayExtract:
				return nil, errors.New("无法在受保护的目录释放并校验 TUN 内核")
			default:
				return nil, errors.New("TUN 中继启动失败，请检查 Wintun 驱动与安全策略")
			}
		case <-tick.C:
			if tunnelReady() {
				return done, nil
			}
		}
	}
}
