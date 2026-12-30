package network

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	relayAccess  = 11
	relayExtract = 12
	relayStart   = 13
)

// The UI never runs elevated. This separate entry point accepts neither a
// path to execute nor subscription data. It runs only the verified embedded
// release with a fixed loopback SOCKS relay configuration.
func RunTunnelWorker(args []string, extract func(string) (string, error)) int {
	if len(args) != 3 || extract == nil || !windows.GetCurrentProcessToken().IsElevated() {
		return relayAccess
	}
	pid, e1 := strconv.ParseUint(args[0], 10, 32)
	created, e2 := strconv.ParseUint(args[1], 10, 64)
	port, e3 := strconv.ParseUint(args[2], 10, 16)
	if e1 != nil || e2 != nil || e3 != nil || pid == 0 || port < 1024 {
		return relayAccess
	}
	worker, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return relayAccess
	}
	defer windows.CloseHandle(worker)
	started, err := workerTime(worker)
	if err != nil || started != created || !sameExecutable(worker) || !alive(worker) {
		return relayAccess
	}

	dir, err := privateRelayDir()
	if err != nil {
		return relayExtract
	}
	defer os.RemoveAll(dir)
	exe, err := extract(dir)
	if err != nil {
		return relayExtract
	}
	if !alive(worker) {
		return relayAccess
	}
	if _, err = TunnelAdapter(); err != nil {
		return relayStart
	}
	if err = runRelay(worker, dir, exe, int(port)); err != nil {
		return relayStart
	}
	return 0
}

func alive(h windows.Handle) bool {
	state, err := windows.WaitForSingleObject(h, 0)
	return err == nil && state == uint32(windows.WAIT_TIMEOUT)
}

func sameExecutable(h windows.Handle) bool {
	path := make([]uint16, 32768)
	n := uint32(len(path))
	if windows.QueryFullProcessImageName(h, 0, &path[0], &n) != nil {
		return false
	}
	own, err := os.Executable()
	if err != nil {
		return false
	}
	a, err := os.Stat(own)
	if err != nil {
		return false
	}
	b, err := os.Stat(windows.UTF16ToString(path[:n]))
	return err == nil && os.SameFile(a, b)
}

func privateRelayDir() (string, error) {
	// Create, never reuse, a directory below an administrator-owned parent.
	// Only SYSTEM and elevated administrators can modify its contents.
	base, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "", err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return "", err
	}
	sa := windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	dir := filepath.Join(base, "myclash-tun-"+rand.Text())
	ptr, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return "", err
	}
	return dir, windows.CreateDirectory(ptr, &sa)
}

func runRelay(worker windows.Handle, dir, exe string, port int) error {
	sysroot, err := windows.GetWindowsDirectory()
	if err != nil {
		return err
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	// Do not inherit CLASH_*, proxy variables, search paths or user settings.
	var block []uint16
	for _, v := range []string{"APPDATA=" + dir, "LOCALAPPDATA=" + dir, "PATH=" + system + ";" + sysroot, "SystemRoot=" + sysroot, "TEMP=" + dir, "TMP=" + dir, "USERPROFILE=" + dir, "WINDIR=" + sysroot} {
		block = append(block, utf16.Encode([]rune(v))...)
		block = append(block, 0)
	}
	block = append(block, 0)
	cfg := base64.StdEncoding.EncodeToString([]byte(windowsRelayConfig(port)))
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine([]string{exe, "-d", dir, "-config", cfg}))
	if err != nil {
		return err
	}
	file, _ := windows.UTF16PtrFromString(exe)
	cwd, _ := windows.UTF16PtrFromString(dir)

	// Assign the suspended core before it can touch routing. If the elevated
	// helper crashes, closing its last job handle also terminates the core.
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(job)
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return err
	}
	si := windows.StartupInfo{Flags: windows.STARTF_USESHOWWINDOW, ShowWindow: windows.SW_HIDE}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	flags := uint32(windows.CREATE_SUSPENDED | windows.CREATE_NEW_CONSOLE | windows.CREATE_UNICODE_ENVIRONMENT)
	if err = windows.CreateProcess(file, line, nil, nil, false, flags, &block[0], cwd, &si, &pi); err != nil {
		return err
	}
	defer windows.CloseHandle(pi.Process)
	defer windows.CloseHandle(pi.Thread)
	defer func() {
		if alive(pi.Process) {
			windows.TerminateProcess(pi.Process, 1)
			windows.WaitForSingleObject(pi.Process, 1000)
		}
	}()
	if err = windows.AssignProcessToJobObject(job, pi.Process); err != nil {
		return err
	}
	if !alive(worker) {
		return errors.New("监护进程已退出")
	}
	if _, err = windows.ResumeThread(pi.Thread); err != nil {
		return err
	}
	which, err := windows.WaitForMultipleObjects([]windows.Handle{worker, pi.Process}, false, windows.INFINITE)
	if err != nil {
		return err
	}
	if which != windows.WAIT_OBJECT_0 {
		return errors.New("TUN 中继已退出")
	}
	stopRelay(pi)
	return nil
}

// Give Mihomo an interrupt in its private console to tear down Wintun, DNS
// and routes normally. The job bounds cleanup if the child stops responding.
func stopRelay(pi windows.ProcessInformation) {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	// A console build might already be attached to the caller's console.
	kernel.NewProc("FreeConsole").Call()
	if ok, _, _ := kernel.NewProc("AttachConsole").Call(uintptr(pi.ProcessId)); ok == 0 {
		return
	}
	defer kernel.NewProc("FreeConsole").Call()
	if ok, _, _ := kernel.NewProc("SetConsoleCtrlHandler").Call(0, 1); ok == 0 {
		return
	}
	if windows.GenerateConsoleCtrlEvent(windows.CTRL_C_EVENT, 0) == nil {
		windows.WaitForSingleObject(pi.Process, 1800)
	}
}
