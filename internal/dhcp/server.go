package dhcp

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/insomniacslk/dhcp/dhcpv4"
	"github.com/insomniacslk/dhcp/dhcpv4/server4"
)

// Server wraps a DHCPv4 listener.
type Server struct {
	cfg       Config
	svc       *Service
	server    *server4.Server
	replyConn *net.UDPConn // egress bound to serverIP (correct NIC on Windows)
	mu        sync.Mutex
	next      uint32
	start     uint32
	end       uint32
	serverIP  net.IP
	mask      net.IPMask
	lease     time.Duration
}

// NewServer builds a DHCP server from config.
func NewServer(cfg Config, svc *Service) (*Server, error) {
	startIP := net.ParseIP(cfg.PoolStart).To4()
	endIP := net.ParseIP(cfg.PoolEnd).To4()
	sip := net.ParseIP(cfg.IPv4).To4()
	mask := net.IPMask(net.ParseIP(cfg.SubnetMask).To4())
	if startIP == nil || endIP == nil || sip == nil || mask == nil {
		return nil, fmt.Errorf("DHCP 地址参数无效")
	}
	hours := cfg.LeaseHours
	if hours <= 0 {
		hours = 24
	}
	return &Server{
		cfg:      cfg,
		svc:      svc,
		start:    ipToUint(startIP),
		end:      ipToUint(endIP),
		next:     ipToUint(startIP),
		serverIP: sip,
		mask:     mask,
		lease:    time.Duration(hours) * time.Hour,
	}, nil
}

// Start begins listening on UDP 67.
func (s *Server) Start(ctx context.Context) error {
	handler := func(conn net.PacketConn, peer net.Addr, m *dhcpv4.DHCPv4) {
		s.handle(conn, peer, m)
	}

	// Prefer binding the server IPv4. Retry: NIC IP may not be ready right after Apply.
	var conn net.PacketConn
	var err error
	bindDesc := s.serverIP.String() + ":67"
	for i := 0; i < 8; i++ {
		if i > 0 {
			time.Sleep(250 * time.Millisecond)
		}
		addr := &net.UDPAddr{IP: append(net.IP(nil), s.serverIP...), Port: 67}
		conn, err = listenDHCP(addr)
		if err == nil {
			break
		}
	}
	if err != nil {
		addr := &net.UDPAddr{IP: net.IPv4zero, Port: 67}
		conn, err = listenDHCP(addr)
		bindDesc = "0.0.0.0:67"
		if err != nil {
			return fmt.Errorf("监听 UDP 67 失败: %w", err)
		}
		s.svc.Log("warn", "无法绑定 "+s.serverIP.String()+":67，已回退到 0.0.0.0:67；将使用本机 IP 专用套接字回包")
	}

	// Dedicated egress socket on serverIP so OFFER/ACK leave the right NIC.
	if rc, rerr := dialDHCPReply(s.serverIP); rerr != nil {
		s.svc.Log("warn", "创建回包套接字失败: "+rerr.Error()+"，将使用监听套接字发送")
	} else {
		s.replyConn = rc
	}

	addr := &net.UDPAddr{IP: net.IPv4zero, Port: 67}
	srv, err := server4.NewServer("", addr, handler, server4.WithConn(conn))
	if err != nil {
		_ = conn.Close()
		if s.replyConn != nil {
			_ = s.replyConn.Close()
			s.replyConn = nil
		}
		return err
	}
	s.server = srv
	s.svc.Log("info", "DHCP 监听 "+bindDesc)
	go func() {
		_ = srv.Serve()
		<-ctx.Done()
		_ = srv.Close()
	}()
	return nil
}

// Close stops the server.
func (s *Server) Close() error {
	var err error
	if s.server != nil {
		err = s.server.Close()
		s.server = nil
	}
	if s.replyConn != nil {
		_ = s.replyConn.Close()
		s.replyConn = nil
	}
	return err
}

func (s *Server) handle(conn net.PacketConn, _ net.Addr, req *dhcpv4.DHCPv4) {
	if req == nil {
		return
	}
	mac := req.ClientHWAddr.String()
	msgType := req.MessageType()
	s.svc.Log("info", fmt.Sprintf("收到 %s 来自 %s", msgType.String(), mac))

	switch msgType {
	case dhcpv4.MessageTypeDiscover:
		ip := s.allocate(mac)
		if ip == nil {
			s.svc.Log("warn", "地址池已耗尽，无法 OFFER "+mac)
			return
		}
		resp, err := dhcpv4.NewReplyFromRequest(req,
			dhcpv4.WithMessageType(dhcpv4.MessageTypeOffer),
			dhcpv4.WithYourIP(ip),
			dhcpv4.WithServerIP(s.serverIP),
			dhcpv4.WithOption(dhcpv4.OptServerIdentifier(s.serverIP)),
			dhcpv4.WithLeaseTime(uint32(s.lease.Seconds())),
			dhcpv4.WithNetmask(s.mask),
			dhcpv4.WithRouter(s.routers()...),
			dhcpv4.WithDNS(s.dns()...),
			dhcpv4.WithBroadcast(true),
		)
		if err != nil {
			s.svc.Log("error", "构造 OFFER 失败: "+err.Error())
			return
		}
		resp.ServerIPAddr = s.serverIP
		s.write(conn, req, resp)
		s.svc.Log("info", fmt.Sprintf("DHCPOFFER %s -> %s", ip, mac))
		s.remember(ip, mac, req.HostName(), "offer")

	case dhcpv4.MessageTypeRequest:
		reqIP := req.RequestedIPAddress()
		if reqIP == nil || reqIP.To4() == nil {
			if ci := req.ClientIPAddr; ci != nil && ci.To4() != nil && !ci.Equal(net.IPv4zero) {
				reqIP = ci
			}
		}
		if reqIP != nil {
			reqIP = reqIP.To4()
		}

		var ip net.IP
		// Reserved MAC always gets its bound IP (ignore client's requested address).
		if rip, ok := s.svc.ReservedIPFor(mac); ok {
			ip = net.ParseIP(rip).To4()
			if ip == nil || !s.inPool(ip) {
				s.svc.Log("warn", "保留地址无效，无法 ACK "+mac)
				return
			}
		} else {
			switch {
			case reqIP != nil && !s.inPool(reqIP):
				s.nak(conn, req, mac, fmt.Sprintf("请求地址 %s 不在地址池内", reqIP))
				return
			case reqIP != nil && !s.canAssign(mac, reqIP):
				s.nak(conn, req, mac, fmt.Sprintf("请求地址 %s 已被占用", reqIP))
				return
			case reqIP != nil:
				ip = reqIP
			default:
				ip = s.allocate(mac)
			}
		}
		if ip == nil {
			s.svc.Log("warn", "无法 ACK，无可用地址 "+mac)
			return
		}
		resp, err := dhcpv4.NewReplyFromRequest(req,
			dhcpv4.WithMessageType(dhcpv4.MessageTypeAck),
			dhcpv4.WithYourIP(ip),
			dhcpv4.WithServerIP(s.serverIP),
			dhcpv4.WithOption(dhcpv4.OptServerIdentifier(s.serverIP)),
			dhcpv4.WithLeaseTime(uint32(s.lease.Seconds())),
			dhcpv4.WithNetmask(s.mask),
			dhcpv4.WithRouter(s.routers()...),
			dhcpv4.WithDNS(s.dns()...),
			dhcpv4.WithBroadcast(true),
		)
		if err != nil {
			s.svc.Log("error", "构造 ACK 失败: "+err.Error())
			return
		}
		resp.ServerIPAddr = s.serverIP
		s.write(conn, req, resp)
		s.svc.Log("info", fmt.Sprintf("DHCPACK %s -> %s", ip, mac))
		s.remember(ip, mac, req.HostName(), "valid")

	case dhcpv4.MessageTypeRelease, dhcpv4.MessageTypeDecline:
		s.svc.Log("info", msgType.String()+" "+mac)
		_ = s.svc.DeleteLease(mac)
	}
}

func (s *Server) nak(conn net.PacketConn, req *dhcpv4.DHCPv4, mac, reason string) {
	resp, err := dhcpv4.NewReplyFromRequest(req,
		dhcpv4.WithMessageType(dhcpv4.MessageTypeNak),
		dhcpv4.WithServerIP(s.serverIP),
		dhcpv4.WithOption(dhcpv4.OptServerIdentifier(s.serverIP)),
		dhcpv4.WithBroadcast(true),
	)
	if err != nil {
		s.svc.Log("error", "构造 NAK 失败: "+err.Error())
		return
	}
	resp.ServerIPAddr = s.serverIP
	s.write(conn, req, resp)
	s.svc.Log("warn", fmt.Sprintf("DHCPNAK %s: %s", mac, reason))
}

// write UDP-broadcasts OFFER/ACK/NAK to limited + subnet broadcast.
// Prefers replyConn (bound to serverIP) so packets leave the correct NIC on Windows.
func (s *Server) write(listenConn net.PacketConn, _ *dhcpv4.DHCPv4, resp *dhcpv4.DHCPv4) {
	resp.SetBroadcast()
	payload := resp.ToBytes()
	dests := []*net.UDPAddr{
		{IP: net.IPv4bcast, Port: 68},
	}
	if sb := s.subnetBroadcast(); sb != nil && !sb.Equal(net.IPv4bcast) {
		dests = append(dests, &net.UDPAddr{IP: sb, Port: 68})
	}

	var out net.PacketConn = listenConn
	if s.replyConn != nil {
		out = s.replyConn
	}

	var lastErr error
	ok := false
	for _, dst := range dests {
		if _, err := out.WriteTo(payload, dst); err != nil {
			lastErr = err
			continue
		}
		ok = true
	}
	// If dedicated reply socket failed, try the listen socket once.
	if !ok && s.replyConn != nil && listenConn != nil {
		for _, dst := range dests {
			if _, err := listenConn.WriteTo(payload, dst); err != nil {
				lastErr = err
				continue
			}
			ok = true
		}
	}
	if !ok && lastErr != nil {
		s.svc.Log("error", "发送失败: "+lastErr.Error())
	}
}

func (s *Server) subnetBroadcast() net.IP {
	ip := s.serverIP.To4()
	m := net.IP(s.mask).To4()
	if ip == nil || m == nil {
		return nil
	}
	return net.IPv4(ip[0]|^m[0], ip[1]|^m[1], ip[2]|^m[2], ip[3]|^m[3])
}

func (s *Server) inPool(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	v := ipToUint(v4)
	return v >= s.start && v <= s.end
}

func (s *Server) canAssign(mac string, ip net.IP) bool {
	if !s.inPool(ip) {
		return false
	}
	want := ip.To4().String()
	macN := normalizeMAC(mac)
	s.svc.mu.RLock()
	defer s.svc.mu.RUnlock()
	if s.svc.cfg.EnableReserve {
		if r, ok := s.svc.reserves[macN]; ok && r.IP != want {
			return false
		}
		for otherMAC, r := range s.svc.reserves {
			if otherMAC != macN && r.IP == want {
				return false
			}
		}
	}
	for otherMAC, l := range s.svc.leases {
		if l.IP != want {
			continue
		}
		if normalizeMAC(otherMAC) != macN && l.Status == "有效" {
			return false
		}
	}
	return true
}

func (s *Server) allocate(mac string) net.IP {
	// Static reservation wins when enabled.
	if rip, ok := s.svc.ReservedIPFor(mac); ok {
		if ip := net.ParseIP(rip).To4(); ip != nil && s.inPool(ip) {
			return ip
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	macN := normalizeMAC(mac)
	// reuse existing lease for MAC if still in pool
	s.svc.mu.RLock()
	if l, ok := s.svc.leases[mac]; ok {
		ip := net.ParseIP(l.IP).To4()
		s.svc.mu.RUnlock()
		if ip != nil {
			v := ipToUint(ip)
			if v >= s.start && v <= s.end {
				return ip
			}
		}
	} else {
		s.svc.mu.RUnlock()
	}

	used := map[uint32]bool{}
	s.svc.mu.RLock()
	for _, l := range s.svc.leases {
		if ip := net.ParseIP(l.IP).To4(); ip != nil {
			used[ipToUint(ip)] = true
		}
	}
	if s.svc.cfg.EnableReserve {
		for rmac, r := range s.svc.reserves {
			if rmac == macN {
				continue
			}
			if ip := net.ParseIP(r.IP).To4(); ip != nil {
				used[ipToUint(ip)] = true
			}
		}
	}
	s.svc.mu.RUnlock()

	for i := uint32(0); i <= s.end-s.start; i++ {
		cand := s.next
		s.next++
		if s.next > s.end {
			s.next = s.start
		}
		if !used[cand] {
			return uintToIP(cand)
		}
	}
	return nil
}

func (s *Server) remember(ip net.IP, mac, hostname, status string) {
	if ip == nil {
		return
	}
	vendor := guessVendor(mac)
	if hostname == "" {
		hostname = "-"
	}
	st := "有效"
	if status == "offer" {
		st = "提供中"
	}
	s.svc.upsertLease(Lease{
		IP:       ip.String(),
		MAC:      mac,
		Hostname: hostname,
		Vendor:   vendor,
		Status:   st,
		ExpireAt: time.Now().Add(s.lease),
	})
}

func (s *Server) routers() []net.IP {
	if s.cfg.Gateway == "" {
		return nil
	}
	ip := net.ParseIP(s.cfg.Gateway).To4()
	if ip == nil {
		return nil
	}
	return []net.IP{ip}
}

func (s *Server) dns() []net.IP {
	if s.cfg.DNS == "" {
		return nil
	}
	ip := net.ParseIP(s.cfg.DNS).To4()
	if ip == nil {
		return nil
	}
	return []net.IP{ip}
}

func guessVendor(mac string) string {
	// OUI lookup from the first 3 octets (local table, not a full IEEE database).
	u := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(mac), "-", ":"))
	if len(u) < 8 {
		return "Unknown"
	}
	prefix := u[:8]
	switch prefix {
	case "00:0c:29", "00:50:56", "00:05:69":
		return "VMware"
	case "08:00:27", "0a:00:27":
		return "VirtualBox"
	case "52:54:00":
		return "QEMU/KVM"
	case "a4:bb:6d", "f8:b1:56", "d0:94:66", "18:66:da", "b8:ca:3a":
		return "Dell"
	case "ac:1f:6b", "3c:ec:ef", "0c:c4:7a", "7c:c2:55":
		return "Supermicro"
	case "00:1e:67", "98:4b:e1", "a4:34:d9", "3c:fd:fe":
		return "Intel"
	case "2c:ea:7f", "ec:b1:d7", "94:57:a5":
		return "HPE"
	case "00:e0:81":
		return "ASRock/Rack"
	case "e4:1f:13", "00:09:6b":
		return "Lenovo"
	}
	return "Unknown"
}
