//go:build windows

package dhcp

import (
	"fmt"
	"net"
	"syscall"
)

// listenDHCP binds UDP for DHCPv4 with SO_REUSEADDR + SO_BROADCAST.
// Bind to the NIC's IPv4 (not 0.0.0.0) so replies leave the correct adapter on Windows.
func listenDHCP(addr *net.UDPAddr) (net.PacketConn, error) {
	if addr == nil {
		addr = &net.UDPAddr{IP: net.IPv4zero, Port: 67}
	}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return nil, err
	}
	if err := setDHCPSockopts(conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

func setDHCPSockopts(conn *net.UDPConn) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		h := syscall.Handle(fd)
		_ = syscall.SetsockoptInt(h, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
		sockErr = syscall.SetsockoptInt(h, syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
	}); err != nil {
		return err
	}
	if sockErr != nil {
		return fmt.Errorf("启用 SO_BROADCAST 失败: %w", sockErr)
	}
	return nil
}

// dialDHCPReply opens a UDP socket bound to the server IPv4 for egress.
// Ensures OFFER/ACK leave via the correct NIC even if we listen on 0.0.0.0.
func dialDHCPReply(serverIP net.IP) (*net.UDPConn, error) {
	ip := serverIP.To4()
	if ip == nil {
		return nil, fmt.Errorf("无效的本机 IPv4")
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: 0})
	if err != nil {
		return nil, err
	}
	if err := setDHCPSockopts(conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}
