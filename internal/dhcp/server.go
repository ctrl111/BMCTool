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
	replyConn net.PacketConn // egress on selected NIC (IP_PKTINFO / bound IP)
	ifIndex   int
	ifName    string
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

	ifi, err := resolveInterface(s.cfg)
	if err != nil {
		return err
	}
	s.ifIndex = ifi.Index
	s.ifName = ifi.Name

	if ferr := ensureDHCPFirewall(); ferr != nil {
		s.svc.Log("warn", "防火墙放行 UDP 67 失败: "+ferr.Error()+"（若收不到 DISCOVER，请手动允许入站）")
	} else {
		s.svc.Log("info", "防火墙已自动放行 UDP 67 入站")
	}

	dropLog := func(msg string) { s.svc.Log("info", msg) }

	var conn net.PacketConn
	for i := 0; i < 8; i++ {
		if i > 0 {
			time.Sleep(250 * time.Millisecond)
		}
		// Still bind 0.0.0.0:67 so DHCP broadcasts are receivable; filter by IfIndex.
		conn, err = newNicListenConn(s.ifIndex, s.ifName, dropLog)
		if err == nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("监听 UDP 67 失败: %w（是不是有别的 DHCP 服务占着 67？）", err)
	}

	if rc, rerr := newNicReplyConn(s.serverIP, s.ifIndex, s.ifName); rerr != nil {
		s.svc.Log("warn", "创建发包套接字失败: "+rerr.Error()+"，将使用监听套接字发送（仍带 IfIndex）")
	} else {
		s.replyConn = rc
		if berr := probeBroadcast(rc); berr != nil {
			s.svc.Log("warn", "试发广播失败: "+berr.Error()+"（以太网可能未插网线）")
		}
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
	s.svc.Log("info", fmt.Sprintf(
		"已启动：收包 0.0.0.0:67，目标网卡 %s(ifIndex=%d)，回包 %s，等待 BMC DISCOVER",
		s.ifName, s.ifIndex, s.serverIP,
	))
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
	mac := normalizeMAC(req.ClientHWAddr.String())
	if mac == "" {
		return
	}
	hostname := req.HostName()
	msgType := req.MessageType()
	s.svc.Log("info", fmt.Sprintf("收到 %s 来自 %s (%s)", msgType.String(), mac, hostnameOrDash(hostname)))

	switch msgType {
	case dhcpv4.MessageTypeDiscover:
		s.handleDiscover(conn, req, mac, hostname)
	case dhcpv4.MessageTypeRequest:
		s.handleRequest(conn, req, mac, hostname)
	case dhcpv4.MessageTypeRelease, dhcpv4.MessageTypeDecline:
		s.svc.Log("info", fmt.Sprintf("客户端释放/拒绝 %s", mac))
		_ = s.svc.DeleteLease(mac)
	}
}

func (s *Server) handleDiscover(conn net.PacketConn, req *dhcpv4.DHCPv4, mac, hostname string) {
	ip := s.allocate(mac, req.RequestedIPAddress())
	if ip == nil {
		s.svc.Log("warn", "地址池已满，无法 OFFER "+mac)
		return
	}
	if err := s.reply(conn, req, dhcpv4.MessageTypeOffer, ip); err != nil {
		s.svc.Log("error", "构造/发送 OFFER 失败: "+err.Error())
		return
	}
	s.remember(ip, mac, hostname, "offer")
	s.svc.Log("info", fmt.Sprintf("发出 OFFER → %s -> %s", ip, mac))
}

func (s *Server) handleRequest(conn net.PacketConn, req *dhcpv4.DHCPv4, mac, hostname string) {
	// Not for us.
	if sid := req.ServerIdentifier(); sid != nil {
		if sid4 := sid.To4(); sid4 != nil && !sid4.Equal(net.IPv4zero) {
			if srv := s.serverIP.To4(); srv != nil && !sid4.Equal(srv) {
				s.svc.Log("info", fmt.Sprintf("忽略 REQUEST（目标 %s 非本机）%s", sid4, mac))
				return
			}
		}
	}

	reqIP := req.RequestedIPAddress()
	if reqIP == nil || reqIP.To4() == nil {
		if ci := req.ClientIPAddr; ci != nil && ci.To4() != nil && !ci.Equal(net.IPv4zero) {
			reqIP = ci
		}
	}
	if reqIP != nil {
		reqIP = reqIP.To4()
	}

	ip := s.pickRequestIP(mac, reqIP)
	if ip == nil {
		if reqIP != nil && s.onServerSubnet(reqIP) {
			// Conflict / cannot give requested address → NAK so BMC rediscovers.
			s.nak(conn, req, mac, fmt.Sprintf("无法分配所请求的 %s", reqIP))
			return
		}
		// Other network or empty request with nothing to do.
		s.svc.Log("info", fmt.Sprintf("REQUEST %s 无可用地址，等待 DISCOVER", mac))
		return
	}

	if err := s.reply(conn, req, dhcpv4.MessageTypeAck, ip); err != nil {
		s.svc.Log("error", "构造/发送 ACK 失败: "+err.Error())
		return
	}
	s.remember(ip, mac, hostname, "online")
	s.svc.Log("info", fmt.Sprintf("%s 上线 %s → %s", mac, ip, hostnameOrDash(hostname)))
}

// pickRequestIP chooses the ACK address for a REQUEST.
// Cable-BMC friendly: after 删除租约, BMC often only sends REQUEST (INIT-REBOOT).
// If its requested IP is free, re-ACK it instead of staying silent or only NAKing.
func (s *Server) pickRequestIP(mac string, reqIP net.IP) net.IP {
	if rip, ok := s.svc.ReservedIPFor(mac); ok {
		ip := net.ParseIP(rip).To4()
		if ip != nil && s.inPool(ip) && !s.isReservedLocal(ip) {
			return ip
		}
		return nil
	}

	if l := s.leaseFor(mac); l != nil {
		ip := net.ParseIP(l.IP).To4()
		if ip != nil && s.inPool(ip) && !s.isReservedLocal(ip) {
			if reqIP != nil && !reqIP.Equal(ip) && s.canAssign(mac, reqIP) {
				return reqIP
			}
			return ip
		}
		_ = s.svc.DeleteLease(mac)
	}

	// No lease (deleted / restarted): re-bind if the asked IP is free on our pool.
	if reqIP != nil {
		if s.canAssign(mac, reqIP) {
			return reqIP
		}
		if s.onServerSubnet(reqIP) {
			return nil // caller NAKs
		}
		return nil
	}

	// REQUEST without address — give a fresh one (rare).
	return s.allocate(mac, nil)
}

func (s *Server) reply(conn net.PacketConn, req *dhcpv4.DHCPv4, mt dhcpv4.MessageType, ip net.IP) error {
	resp, err := dhcpv4.NewReplyFromRequest(req,
		dhcpv4.WithMessageType(mt),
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
		return err
	}
	resp.ServerIPAddr = s.serverIP
	s.write(conn, req, resp)
	return nil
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

func (s *Server) onServerSubnet(ip net.IP) bool {
	v4 := ip.To4()
	host := s.serverIP.To4()
	m := net.IP(s.mask).To4()
	if v4 == nil || host == nil || m == nil {
		return false
	}
	return sameSubnet4(host, v4, net.IPMask(m))
}

func (s *Server) hasLease(mac string) bool {
	return s.leaseFor(mac) != nil
}

// leaseFor returns the lease for MAC (supports colon MAC or compact key like reference 客户端键).
func (s *Server) leaseFor(mac string) *Lease {
	macN := normalizeMAC(mac)
	compact := strings.ReplaceAll(macN, ":", "")
	s.svc.mu.RLock()
	defer s.svc.mu.RUnlock()
	if l, ok := s.svc.leases[macN]; ok {
		cp := *l
		return &cp
	}
	if l, ok := s.svc.leases[compact]; ok {
		cp := *l
		return &cp
	}
	for k, l := range s.svc.leases {
		nk := normalizeMAC(k)
		if nk == macN || strings.ReplaceAll(nk, ":", "") == compact {
			cp := *l
			return &cp
		}
	}
	return nil
}

func hostnameOrDash(h string) string {
	h = strings.TrimSpace(h)
	if h == "" {
		return "-"
	}
	return h
}

// probeBroadcast sends a tiny UDP datagram to 255.255.255.255:68 to verify
// the egress NIC can transmit broadcasts (same self-check as the reference tool).
func probeBroadcast(conn net.PacketConn) error {
	if conn == nil {
		return fmt.Errorf("无发包套接字")
	}
	_, err := conn.WriteTo([]byte{0}, &net.UDPAddr{IP: net.IPv4bcast, Port: 68})
	return err
}

// isReservedLocal reports IPs that must never be leased (this host / net / broadcast).
func (s *Server) isReservedLocal(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return true
	}
	if v4.Equal(s.serverIP) {
		return true
	}
	m := net.IP(s.mask).To4()
	if m == nil {
		return false
	}
	host := s.serverIP.To4()
	if host == nil {
		return false
	}
	network := ipToUint(host.Mask(net.IPMask(m)))
	bcast := network | ^ipToUint(m)
	v := ipToUint(v4)
	return v == network || v == bcast
}

func (s *Server) canAssign(mac string, ip net.IP) bool {
	if !s.inPool(ip) || s.isReservedLocal(ip) {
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
		if normalizeMAC(otherMAC) != macN && (l.Status == "有效" || l.Status == "在线" || l.Status == "提供中") {
			return false
		}
	}
	return true
}

func (s *Server) allocate(mac string, prefer net.IP) net.IP {
	macN := normalizeMAC(mac)
	if rip, ok := s.svc.ReservedIPFor(macN); ok {
		if ip := net.ParseIP(rip).To4(); ip != nil && s.inPool(ip) && !s.isReservedLocal(ip) {
			return ip
		}
	}

	// Sticky: same MAC keeps its previous IP (网线直连 BMC 反复请求时稳定).
	if l := s.leaseFor(macN); l != nil {
		if ip := net.ParseIP(l.IP).To4(); ip != nil && s.inPool(ip) && !s.isReservedLocal(ip) {
			return ip
		}
	}

	if prefer != nil {
		if p := prefer.To4(); p != nil && s.canAssign(macN, p) {
			return p
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	used := map[uint32]bool{}
	if sip := s.serverIP.To4(); sip != nil {
		used[ipToUint(sip)] = true
	}
	if m := net.IP(s.mask).To4(); m != nil {
		if host := s.serverIP.To4(); host != nil {
			network := ipToUint(host.Mask(net.IPMask(m)))
			bcast := network | ^ipToUint(m)
			used[network] = true
			used[bcast] = true
		}
	}

	s.svc.mu.RLock()
	for otherMAC, l := range s.svc.leases {
		if normalizeMAC(otherMAC) == macN {
			continue
		}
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

	// Prefer 本机IP+1 first (same as reference DHCP tool), then walk the pool.
	hostU := ipToUint(s.serverIP.To4())
	preferStart := hostU + 1
	if preferStart >= s.start && preferStart <= s.end {
		s.next = preferStart
	}

	for i := uint32(0); i <= s.end-s.start; i++ {
		cand := s.next
		s.next++
		if s.next > s.end {
			s.next = s.start
		}
		if used[cand] || cand == hostU {
			continue
		}
		return uintToIP(cand)
	}
	return nil
}

func (s *Server) remember(ip net.IP, mac, hostname, status string) {
	if ip == nil {
		return
	}
	mac = normalizeMAC(mac)
	vendor := guessVendor(mac)
	if hostname == "" {
		hostname = "-"
	}
	st := "在线"
	switch status {
	case "offer":
		st = "提供中"
	case "valid", "online":
		st = "在线"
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
