package dhcp

import (
	"fmt"
	"net"
	"sync/atomic"
	"time"

	"golang.org/x/net/ipv4"
)

// nicPacketConn is a UDP PacketConn bound for DHCP that:
//   - listens on 0.0.0.0 (or a unicast IP) so broadcasts are receivable
//   - uses IP_PKTINFO (IfIndex) to accept only packets arriving on ifIndex when available
//   - sends with IP_PKTINFO so OFFER/ACK egress on that same NIC when available
//
// On Windows, golang.org/x/net/ipv4 ControlMessage is unimplemented; we fall back to
// a native WSARecvMsg/IP_PKTINFO path (see pktconn_windows.go). If that also fails,
// we still accept packets (do NOT drop-all) and rely on replyConn bound to serverIP
// for correct egress.
type nicPacketConn struct {
	udp       *net.UDPConn
	pc        *ipv4.PacketConn
	ifIndex   int
	ifName    string
	dropLog   func(string)
	dropCount atomic.Uint64
	pktinfoOK bool
	// winNative is set when Windows IP_PKTINFO via ReadMsgUDP is active.
	winNative bool
}

func newNicListenConn(ifIndex int, ifName string, dropLog func(string)) (net.PacketConn, error) {
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 67})
	if err != nil {
		return nil, err
	}
	if err := setDHCPSockopts(udp); err != nil {
		_ = udp.Close()
		return nil, err
	}
	return wrapNicPacketConn(udp, ifIndex, ifName, dropLog)
}

func newNicReplyConn(serverIP net.IP, ifIndex int, ifName string) (net.PacketConn, error) {
	ip := serverIP.To4()
	if ip == nil {
		return nil, fmt.Errorf("无效的本机 IPv4")
	}
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: 0})
	if err != nil {
		return nil, err
	}
	if err := setDHCPSockopts(udp); err != nil {
		_ = udp.Close()
		return nil, err
	}
	return wrapNicPacketConn(udp, ifIndex, ifName, nil)
}

func wrapNicPacketConn(udp *net.UDPConn, ifIndex int, ifName string, dropLog func(string)) (*nicPacketConn, error) {
	pc := ipv4.NewPacketConn(udp)
	c := &nicPacketConn{
		udp:     udp,
		pc:      pc,
		ifIndex: ifIndex,
		ifName:  ifName,
		dropLog: dropLog,
	}

	if err := pc.SetControlMessage(ipv4.FlagInterface, true); err == nil {
		c.pktinfoOK = true
		return c, nil
	}

	// Windows (and any platform without x/net PKTINFO): try native enable.
	if ok, err := enableNativePktinfo(udp); ok {
		c.pktinfoOK = true
		c.winNative = true
		if dropLog != nil {
			dropLog("已启用 Windows 原生 IP_PKTINFO，按网卡过滤入站 DHCP")
		}
		return c, nil
	} else if err != nil && dropLog != nil {
		dropLog("启用 IP_PKTINFO 失败: " + err.Error() + "，将接收全部入站 DHCP（回包仍走本机服务 IP 网卡）")
	} else if dropLog != nil {
		dropLog("当前平台无法按网卡过滤 DHCP 入站，将接收全部报文（回包仍走本机服务 IP 网卡）")
	}
	// Critical: do NOT drop packets when filtering is unavailable — that made
	// Windows DHCP appear "running" while never seeing DISCOVER.
	return c, nil
}

func (c *nicPacketConn) ReadFrom(b []byte) (int, net.Addr, error) {
	for {
		var (
			n      int
			ifIdx  int
			src    net.Addr
			err    error
			haveIF bool
		)

		if c.winNative {
			n, ifIdx, src, err = readFromWithPktinfo(c.udp, b)
			haveIF = err == nil && ifIdx > 0
		} else if c.pktinfoOK {
			var cm *ipv4.ControlMessage
			n, cm, src, err = c.pc.ReadFrom(b)
			if cm != nil && cm.IfIndex > 0 {
				ifIdx = cm.IfIndex
				haveIF = true
			}
		} else {
			n, src, err = c.udp.ReadFrom(b)
		}
		if err != nil {
			return 0, nil, err
		}

		if c.ifIndex <= 0 || !c.pktinfoOK {
			return n, src, nil
		}
		if !haveIF {
			// Native/Windows parse can miss IfIndex; never drop-all or DHCP looks "running" but dead.
			return n, src, nil
		}
		if ifIdx != c.ifIndex {
			c.noteDrop(fmt.Sprintf("忽略非指定网卡的 DHCP 请求 ifIndex=%d（仅服务 %d/%s）", ifIdx, c.ifIndex, c.ifName))
			continue
		}
		return n, src, nil
	}
}

func (c *nicPacketConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	if c.winNative && c.ifIndex > 0 {
		if n, err := writeToWithPktinfo(c.udp, b, addr, c.ifIndex); err == nil {
			return n, nil
		}
		// Fall through to plain send if native sendmsg failed.
	}
	if c.pktinfoOK && !c.winNative && c.ifIndex > 0 {
		cm := &ipv4.ControlMessage{IfIndex: c.ifIndex}
		if n, err := c.pc.WriteTo(b, cm, addr); err == nil {
			return n, nil
		}
	}
	return c.udp.WriteTo(b, addr)
}

func (c *nicPacketConn) Close() error {
	return c.pc.Close()
}

func (c *nicPacketConn) LocalAddr() net.Addr {
	return c.udp.LocalAddr()
}

func (c *nicPacketConn) SetDeadline(t time.Time) error {
	return c.udp.SetDeadline(t)
}

func (c *nicPacketConn) SetReadDeadline(t time.Time) error {
	return c.udp.SetReadDeadline(t)
}

func (c *nicPacketConn) SetWriteDeadline(t time.Time) error {
	return c.udp.SetWriteDeadline(t)
}

func (c *nicPacketConn) noteDrop(msg string) {
	n := c.dropCount.Add(1)
	// Rate-limit: first drop + every 32nd.
	if c.dropLog != nil && (n == 1 || n%32 == 0) {
		c.dropLog(msg)
	}
}
