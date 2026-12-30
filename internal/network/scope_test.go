package network

import (
	"encoding/base64"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestScopes(t *testing.T) {
	if !ScopeSupported("local") || ScopeSupported("unknown") || ScopeSupported("tun") != TunnelSupported() {
		t.Fatal("scope mismatch")
	}
	if runtime.GOOS == "windows" && (!ScopeSupported("system") || !TunnelSupported()) {
		t.Fatal("missing Windows network scopes")
	}
}
func TestWindowsRelayConfig(t *testing.T) {
	cfg := windowsRelayConfig(19789)
	for _, s := range []string{"device: myclash", "auto-route: true", "auto-detect-interface: true", "server: 127.0.0.1, port: 19789, udp: true", "MATCH,local"} {
		if !strings.Contains(cfg, s) {
			t.Errorf("missing %s", s)
		}
	}
	for _, s := range []string{"lo0", "external-controller", "proxy-providers", "allow-lan", "mixed-port", "interface-name:"} {
		if strings.Contains(cfg, s) {
			t.Errorf("unexpected %s", s)
		}
	}
	if core := os.Getenv("MYCLASH_TEST_CORE"); core != "" {
		// Parse only. Never activate a virtual adapter in automated tests.
		cmd := exec.Command(core, "-d", t.TempDir(), "-t", "-config", base64.StdEncoding.EncodeToString([]byte(cfg)))
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(b), err)
		}
	}
}
