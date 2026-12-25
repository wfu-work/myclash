package network

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// A privileged, short-lived relay only sees a compiled-in SOCKS configuration.
// It never receives subscription data, a controller or a writable config path.
const relayYAML = `log-level: warning
ipv6: true
tun:
  enable: true
  stack: mixed
  auto-route: true
  auto-detect-interface: true
  dns-hijack: ["any:53", "tcp://any:53"]
dns:
  enable: true
  enhanced-mode: fake-ip
  fake-ip-range: 198.18.0.1/16
  nameserver: [https://1.1.1.1/dns-query]
proxies:
  - {name: local, type: socks5, server: 127.0.0.1, port: %d, udp: true, interface-name: lo0}
rules: ["MATCH,local"]
`

// SHA-256 of the extracted, unmodified darwin-arm64 v1.19.36 release.
// Authenticate the root-private copy, avoiding a check/use race on the source.
const relayDigest = "ab7097e9c93227b6f60db8640b3a5057d87e6120ccaaced8f3a4f2381569618d"

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
func relayScript(binary string, port, pid, parent int) string {
	return fmt.Sprintf(`set -eu
export PATH=/usr/bin:/bin:/usr/sbin:/sbin
umask 077
D="$(/usr/bin/mktemp -d /private/var/tmp/myclash.XXXXXXXX)"
child=''
cleanup() {
  if [ -n "$child" ]; then kill -TERM "$child" 2>/dev/null || :; wait "$child" || :; fi
  /bin/rm -r "$D"
}
trap cleanup EXIT
trap 'exit 1' INT TERM HUP
/bin/cat %s > "$D/mihomo"
hash="$(/usr/bin/shasum -a 256 "$D/mihomo" | /usr/bin/awk '{print $1}')"
[ "$hash" = "%s" ] || exit 2
/bin/chmod 700 "$D/mihomo"
/bin/cat > "$D/config.yaml" <<'END_CONFIG'
%sEND_CONFIG
alive() { kill -0 %d 2>/dev/null && kill -0 %d 2>/dev/null; }
alive || exit 3
cd "$D"
/usr/bin/env -i HOME="$D" PATH="$PATH" "$D/mihomo" -d "$D" </dev/null >/dev/null 2>&1 &
child=$!
while alive && kill -0 "$child" 2>/dev/null; do /bin/sleep 1; done
`, shellQuote(binary), relayDigest, fmt.Sprintf(relayYAML, port), pid, parent)
}

func TunnelSupported() bool { return runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" }
func tunPresent() bool {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if strings.HasPrefix(a.String(), "198.18.0.1/") {
			return true
		}
	}
	return false
}
func TunnelAdapter() (string, error) {
	if !TunnelSupported() {
		return "", errors.New("内置 TUN 中继仅适用于 Apple 芯片 Mac")
	}
	if tunPresent() {
		return "", errors.New("检测到已有 TUN，请先关闭其他 VPN 的虚拟网卡")
	}
	return Adapter()
}

func bypassAdapter(r command, hasFakeIP bool) string {
	foreign := hasFakeIP
	if !foreign {
		if route, e := r("/sbin/route", "-n", "get", "1.1.1.1"); e == nil {
			for line := range strings.SplitSeq(route, "\n") {
				f := strings.Fields(line)
				if len(f) == 2 && f[0] == "interface:" && strings.HasPrefix(f[1], "utun") {
					foreign = true
					break
				}
			}
		}
	}
	if !foreign {
		return ""
	}
	iface, e := adapter(r)
	if e != nil {
		return ""
	}
	return iface
}

// BypassAdapter returns the default physical network interface when another
// VPN's utun interface is active on macOS so direct core sessions are not
// hijacked into the foreign tunnel.
func BypassAdapter() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	return bypassAdapter(run, tunPresent())
}
func StartTunnel(ctx context.Context, binary string, port, pid int) (<-chan struct{}, error) {
	if _, e := TunnelAdapter(); e != nil {
		return nil, e
	}
	code := `on run argv
 do shell script (item 1 of argv) with administrator privileges
end run`
	cmd := exec.Command("/usr/bin/osascript", "-e", code, "--", relayScript(binary, port, pid, os.Getpid()))
	if e := cmd.Start(); e != nil {
		return nil, errors.New("无法启动系统授权")
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	timeout := time.NewTimer(80 * time.Second)
	defer timeout.Stop()
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return nil, errors.New("TUN 授权取消或内核校验失败，请使用官方配套内核")
		case <-timeout.C:
			return done, errors.New("未检测到 TUN 网卡，已取消连接")
		case <-ctx.Done():
			return done, ctx.Err()
		case <-tick.C:
			if tunPresent() {
				// Route lookup only. It sends no packet.
				route, e := run("/sbin/route", "-n", "get", "1.1.1.1")
				if e == nil && strings.Contains(route, "interface: utun") {
					return done, nil
				}
			}
		}
	}
}
