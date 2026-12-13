//go:build !windows

package discovery

import "net"

func listenDHCPSniff(addr *net.UDPAddr) (net.PacketConn, error) {
	if addr == nil {
		addr = &net.UDPAddr{IP: net.IPv4zero, Port: 67}
	}
	return net.ListenUDP("udp4", addr)
}
