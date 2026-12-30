package network

import (
	"fmt"
	"net"
	"runtime"
	"strings"
)

func ScopeSupported(scope string) bool {
	switch scope {
	case "local":
		return true
	case "system":
		return runtime.GOOS == "darwin" || runtime.GOOS == "windows"
	case "tun":
		return TunnelSupported()
	}
	return false
}

const TunnelWorkerFlag = "--myclash-tun-relay"

// A privileged, short-lived relay only sees a compiled-in SOCKS configuration.
// It never receives subscription data, a controller or a writable config path.
const relayTemplate = `log-level: warning
ipv6: true
tun:
%s  enable: true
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
  - {name: local, type: socks5, server: 127.0.0.1, port: %d, udp: true%s}
rules: ["MATCH,local"]
`

const tunDevice = "myclash"

func windowsRelayConfig(port int) string {
	// Windows routes loopback locally. A macOS lo0 binding would fail here.
	return fmt.Sprintf(relayTemplate, "  device: "+tunDevice+"\n", port, "")
}

func tunPresent() bool {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if strings.HasPrefix(a.String(), "198.18.0.1/") {
			return true
		}
	}
	return false
}
