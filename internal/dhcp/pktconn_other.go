//go:build !windows

package dhcp

import "net"

func enableNativePktinfo(_ *net.UDPConn) (bool, error) {
	return false, nil
}

func readFromWithPktinfo(udp *net.UDPConn, b []byte) (n, ifIndex int, src net.Addr, err error) {
	n, src, err = udp.ReadFrom(b)
	return n, 0, src, err
}

func writeToWithPktinfo(udp *net.UDPConn, b []byte, addr net.Addr, _ int) (int, error) {
	return udp.WriteTo(b, addr)
}
