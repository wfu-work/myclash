package network

import (
	"net"
	"syscall"
)

// Only used for the explicit direct IP comparison. Bind the socket to the
// physical interface so a TUN route cannot silently capture both measurements.
func DirectDialer(tun bool) *net.Dialer {
	iface := BypassAdapter()
	if tun && iface == "" {
		iface, _ = Adapter()
	}
	if iface == "" {
		if tun {
			return nil
		}
		return &net.Dialer{}
	}
	nic, err := net.InterfaceByName(iface)
	if err != nil {
		return nil
	}
	return &net.Dialer{Control: func(network, address string, raw syscall.RawConn) error {
		var e error
		err := raw.Control(func(fd uintptr) {
			if network == "tcp6" {
				e = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IPV6, syscall.IPV6_BOUND_IF, nic.Index)
			} else {
				e = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_BOUND_IF, nic.Index)
			}
		})
		if err != nil {
			return err
		}
		return e
	}}
}
