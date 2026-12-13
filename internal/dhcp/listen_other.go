//go:build !windows

package dhcp

import "net"

func listenDHCP(addr *net.UDPAddr) (net.PacketConn, error) {
	if addr == nil {
		addr = &net.UDPAddr{IP: net.IPv4zero, Port: 67}
	}
	return net.ListenUDP("udp4", addr)
}

func dialDHCPReply(serverIP net.IP) (*net.UDPConn, error) {
	ip := serverIP.To4()
	if ip == nil {
		return nil, net.InvalidAddrError("invalid server IP")
	}
	return net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: 0})
}
