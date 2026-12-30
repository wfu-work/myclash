//go:build !windows

package network

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"strings"
	"testing"
)

type host struct {
	settings map[string]entry
	fail     string
	pac      bool
	writes   int
}

func hostFixture() *host {
	return &host{settings: map[string]entry{
		"webproxy":           {"127.0.0.1", "7897", true},
		"securewebproxy":     {"old.example", "9090", false},
		"socksfirewallproxy": {"", "0", false},
	}}
}
func (h *host) cmd(bin string, args ...string) (string, error) {
	if bin == "/sbin/route" {
		return "interface: en1", nil
	}
	if bin != setup {
		panic(bin)
	}
	opt := args[0]
	if opt == "-listnetworkserviceorder" {
		return "(1) Wi-Fi Home\n(Hardware Port: Wi-Fi, Device: en1)\n", nil
	}
	if args[1] != "Wi-Fi Home" {
		panic("wrong service")
	}
	switch opt {
	case "-getautoproxyurl":
		if h.pac {
			return "Enabled: Yes", nil
		}
		return "Enabled: No", nil
	case "-getproxyautodiscovery":
		return "Auto Proxy Discovery: Off", nil
	}
	k := strings.TrimSuffix(opt[4:], "state")
	old, ok := h.settings[k]
	if !ok {
		panic(opt)
	}
	if strings.HasPrefix(opt, "-get") {
		yn := "No"
		if old.Enabled {
			yn = "Yes"
		}
		return fmt.Sprintf("Enabled: %s\nServer: %s\nPort: %s\nAuthenticated Proxy Enabled: 0", yn, old.Server, old.Port), nil
	}
	if h.fail == opt {
		return "", errors.New("injected")
	}
	h.writes++
	if strings.HasSuffix(opt, "state") {
		old.Enabled = args[2] == "on"
		h.settings[k] = old
	} else {
		h.settings[k] = entry{args[2], args[3], true}
	}
	return "", nil
}

func TestRestore(t *testing.T) {
	h := hostFixture()
	old := maps.Clone(h.settings)
	dir := t.TempDir()
	p := New(dir)
	p.run = h.cmd
	if e := p.Enable(7890); e != nil {
		t.Fatal(e)
	}
	if !p.Pending() {
		t.Fatal("missing backup")
	}
	if e := p.Enable(1234); e == nil {
		t.Fatal("overwrote backup")
	}
	// An external app has since replaced one entry.
	other := entry{"localhost", "4444", true}
	h.settings["socksfirewallproxy"] = other
	p = New(dir)
	p.run = h.cmd
	if e := p.Restore(); e != nil {
		t.Fatal(e)
	}
	old["socksfirewallproxy"] = other
	if !maps.Equal(old, h.settings) || p.Pending() {
		t.Fatal(h.settings)
	}
}
func TestRollback(t *testing.T) {
	h := hostFixture()
	p := New(t.TempDir())
	p.run = h.cmd
	h.pac = true
	if p.Enable(7890) == nil || h.writes != 0 {
		t.Fatal("overrode PAC")
	}
	h.pac = false
	h.fail = "-setsecurewebproxy"
	initial := maps.Clone(h.settings)
	if p.Enable(7890) == nil || !maps.Equal(initial, h.settings) || p.Pending() {
		t.Fatal("rollback", h.settings)
	}
}
func TestRestoreRetry(t *testing.T) {
	h := hostFixture()
	p := New(t.TempDir())
	p.run = h.cmd
	if e := p.Enable(7890); e != nil {
		t.Fatal(e)
	}
	h.fail = "-setwebproxy"
	if p.Restore() == nil || !p.Pending() {
		t.Fatal("no retry")
	}
	h.fail = ""
	if e := p.Restore(); e != nil || p.Pending() {
		t.Fatal(e)
	}
}

func TestRestoreRetryDisabledProxy(t *testing.T) {
	h := hostFixture()
	old := h.settings["securewebproxy"]
	dir := t.TempDir()
	p := New(dir)
	p.run = h.cmd
	if err := p.Enable(7890); err != nil {
		t.Fatal(err)
	}
	// networksetup enables the previous address when writing it back.
	// Simulate a failure between that write and switching it off.
	h.fail = "-setsecurewebproxystate"
	if err := p.Restore(); err == nil || !p.Pending() {
		t.Fatal("failed to retain the backup")
	}
	h.fail = ""
	p = New(dir)
	p.run = h.cmd
	if err := p.Restore(); err != nil || p.Pending() || h.settings["securewebproxy"] != old {
		t.Fatalf("retry left a previously disabled HTTPS proxy enabled: %+v, %v", h.settings, err)
	}
}

func TestRelay(t *testing.T) {
	if !TunnelSupported() {
		t.Skip()
	}
	script := relayScript("/tmp/O'Brien/内核", 7890, 123, 456)
	// Parse only. No authorization dialog, routing changes or privileged operations.
	check := exec.Command("/bin/sh", "-n")
	check.Stdin = strings.NewReader(script)
	if b, e := check.CombinedOutput(); e != nil {
		t.Fatal(string(b), e)
	}
	if core := os.Getenv("MYCLASH_TEST_CORE"); core != "" {
		cmd := exec.Command(core, "-d", t.TempDir(), "-t", "-f", "/dev/stdin")
		cmd.Stdin = strings.NewReader(fmt.Sprintf(relayTemplate, "", 7890, ", interface-name: lo0"))
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(string(b), e)
		}
	}
}

func TestBypassAdapter(t *testing.T) {
	noTun := func(bin string, args ...string) (string, error) {
		return "   route to: 1.1.1.1\n  interface: en0\n", nil
	}
	withUtun := func(bin string, args ...string) (string, error) {
		if len(args) >= 3 && args[2] == "1.1.1.1" {
			return "   route to: 1.1.1.1\n  interface: utun1024\n", nil
		}
		return "   route to: default\n  interface: en0\n", nil
	}
	brokenDefault := func(bin string, args ...string) (string, error) {
		return "  interface: utun9\n", nil
	}
	if got := bypassAdapter(noTun, false); got != "" {
		t.Fatalf("expected no bypass without foreign tun, got %q", got)
	}
	if got := bypassAdapter(noTun, true); got != "en0" {
		t.Fatalf("expected en0 when fake-ip tun present, got %q", got)
	}
	if got := bypassAdapter(withUtun, false); got != "en0" {
		t.Fatalf("expected en0 when 1.1.1.1 routes via utun, got %q", got)
	}
	if got := bypassAdapter(brokenDefault, true); got != "" {
		t.Fatalf("expected empty fallback when no physical default route, got %q", got)
	}
}
