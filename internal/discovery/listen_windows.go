//go:build windows

package discovery

import (
	"fmt"
	"net"
	"syscall"
)

func listenDHCPSniff(addr *net.UDPAddr) (net.PacketConn, error) {
	if addr == nil {
		addr = &net.UDPAddr{IP: net.IPv4zero, Port: 67}
	}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return nil, err
	}
	if err := setUDPSockopts(conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

func setUDPSockopts(conn *net.UDPConn) error {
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
