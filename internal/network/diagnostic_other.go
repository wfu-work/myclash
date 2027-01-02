//go:build !darwin

package network

import "net"

func DirectDialer(bool) *net.Dialer { return &net.Dialer{} }
