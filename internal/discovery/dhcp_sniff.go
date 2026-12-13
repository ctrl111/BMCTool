package discovery

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/insomniacslk/dhcp/dhcpv4"

	"github.com/bmctool/bmctool/internal/dhcp"
)

func (s *Service) runDHCPSniff(ctx context.Context, nic *dhcp.InterfaceInfo) {
	var bindIP net.IP
	for _, a := range nic.Addresses {
		if ip := net.ParseIP(a.IP); ip != nil && ip.To4() != nil && !strings.HasPrefix(a.IP, "169.254.") {
			bindIP = ip.To4()
			break
		}
	}

	var conn net.PacketConn
	var err error
	var bindDesc string
	if bindIP != nil {
		bindDesc = bindIP.String() + ":67"
		conn, err = listenDHCPSniff(&net.UDPAddr{IP: append(net.IP(nil), bindIP...), Port: 67})
	}
	if conn == nil {
		bindDesc = "0.0.0.0:67"
		conn, err = listenDHCPSniff(&net.UDPAddr{IP: net.IPv4zero, Port: 67})
	}
	if err != nil {
		warn := fmt.Sprintf("DHCP 监听失败（%s）：%v。若本工具 DHCP 服务正在运行请先停止；ARP/SSDP 仍会继续。", bindDesc, err)
		s.setDHCPListening(false, warn)
		s.log("warn", warn)
		return
	}
	defer conn.Close()

	s.setDHCPListening(true, "")
	s.log("info", fmt.Sprintf("DHCP 被动监听已开启 · %s（只收不答）", bindDesc))

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	buf := make([]byte, 1500)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _, err := conn.ReadFrom(buf)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			if ctx.Err() != nil {
				return
			}
			s.log("warn", fmt.Sprintf("DHCP 读取异常: %v", err))
			continue
		}
		if n < 240 {
			continue
		}
		msg, err := dhcpv4.FromBytes(buf[:n])
		if err != nil || msg == nil {
			continue
		}
		s.handleDHCPMessage(msg)
	}
}

func (s *Service) handleDHCPMessage(msg *dhcpv4.DHCPv4) {
	mt := msg.MessageType()
	// Only client-originated messages are useful for discovering BMC addresses.
	switch mt {
	case dhcpv4.MessageTypeDiscover, dhcpv4.MessageTypeRequest,
		dhcpv4.MessageTypeDecline, dhcpv4.MessageTypeRelease, dhcpv4.MessageTypeInform:
	default:
		return
	}

	mac := normalizeMAC(msg.ClientHWAddr.String())
	ip := ""
	if req := msg.RequestedIPAddress(); req != nil && req.To4() != nil {
		ip = req.To4().String()
	}
	if ip == "" && msg.ClientIPAddr != nil && msg.ClientIPAddr.To4() != nil {
		cip := msg.ClientIPAddr.To4().String()
		if cip != "0.0.0.0" {
			ip = cip
		}
	}
	mask := ""
	if sm := msg.SubnetMask(); len(sm) == 4 {
		mask = net.IP(sm).String()
	}
	hostname := strings.TrimSpace(msg.HostName())

	note := fmt.Sprintf("DHCP %s", mt.String())
	if ip == "" {
		// No IP yet — still log MAC so operator knows BMC is talking.
		s.log("info", fmt.Sprintf("收到 DHCP %s · MAC %s（无 Requested IP，可开本工具 DHCP 分配地址）", mt.String(), macOrDash(mac)))
		return
	}

	s.addHit(Hit{
		IP:       ip,
		MAC:      mac,
		Mask:     mask,
		Source:   "dhcp",
		Hostname: hostname,
		Note:     note,
	})
}
