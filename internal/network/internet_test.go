package network

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type testInternet struct {
	current               internetConfig
	writes                int
	failBefore, failAfter bool
	readError             bool
}

func (h *testInternet) read() (internetConfig, error) {
	if h.readError {
		return internetConfig{}, errors.New("read failed")
	}
	return h.current, nil
}
func (h *testInternet) write(c internetConfig) error {
	h.writes++
	if h.failBefore {
		return errors.New("write failed")
	}
	h.current = c
	if h.failAfter {
		h.failAfter = false
		return errors.New("notification failed")
	}
	return nil
}
func testProxy(t *testing.T, old internetConfig) (*internetProxy, *testInternet) {
	h := &testInternet{current: old}
	return &internetProxy{filepath.Join(t.TempDir(), "restore.json"), h}, h
}
func TestInternetRestore(t *testing.T) {
	for _, original := range []internetConfig{
		{direct, ""}, {direct | autoDetect, "disabled:8080"}, {direct | manual, "http=host1:8080;https=host2:9090"},
		{direct | manual | autoDetect, "old:7890"},
	} {
		p, h := testProxy(t, original)
		if err := p.Enable(17890); err != nil {
			t.Fatal(err)
		}
		if h.current != (internetConfig{direct | manual, "127.0.0.1:17890"}) || !p.Pending() {
			t.Fatal(h.current)
		}
		if p.Enable(17891) == nil || h.writes != 1 {
			t.Fatal("overwrote backup")
		}
		// The process that restores need not be the process that took ownership.
		restarted := internetProxy{p.path, h}
		if err := restarted.Restore(); err != nil || h.current != original || p.Pending() {
			t.Fatal(err, h.current)
		}
		if err := p.Restore(); err != nil || h.writes != 2 {
			t.Fatal("restore not idempotent")
		}
	}
}
func TestInternetRollback(t *testing.T) {
	old := internetConfig{direct | autoDetect, ""}
	p, h := testProxy(t, old)
	h.failAfter = true
	if err := p.Enable(7890); err == nil || h.current != old || p.Pending() {
		t.Fatal("missing rollback", err, h.current)
	}
	if err := p.Enable(7890); err != nil {
		t.Fatal(err)
	}
	h.failBefore = true
	if err := p.Restore(); err == nil || !p.Pending() {
		t.Fatal("lost failed backup")
	}
	h.failBefore = false
	if err := p.Restore(); err != nil || p.Pending() || h.current != old {
		t.Fatal("retry failed", err)
	}
}
func TestInternetExternalChange(t *testing.T) {
	p, h := testProxy(t, internetConfig{direct, ""})
	if err := p.Enable(7890); err != nil {
		t.Fatal(err)
	}
	user := internetConfig{direct | manual, "other:1234"}
	h.current = user
	if err := p.Restore(); err != nil || p.Pending() || h.current != user || h.writes != 1 {
		t.Fatal("external proxy overwritten", err)
	}
}
func TestInternetRefuseUnsafeSettings(t *testing.T) {
	for _, c := range []internetConfig{{direct | autoURL, ""}, {direct | manual, "name:password@host:81"}, {direct | manual, "127.0.0.1:7890"}} {
		p, h := testProxy(t, c)
		if p.Enable(7890) == nil || p.Pending() || h.writes != 0 {
			t.Fatal(c)
		}
	}
	p, h := testProxy(t, internetConfig{direct, ""})
	h.readError = true
	if p.Enable(7890) == nil || p.Pending() || h.writes != 0 {
		t.Fatal("wrote after read error")
	}
	h.readError = false
	if err := os.WriteFile(p.path, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if p.Restore() == nil || !p.Pending() || h.writes != 0 {
		t.Fatal("damaged backup discarded")
	}
}
