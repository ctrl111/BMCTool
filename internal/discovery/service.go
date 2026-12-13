package discovery

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bmctool/bmctool/internal/dhcp"
)

const maxLogs = 200

// Service runs passive BMC discovery on a selected NIC.
type Service struct {
	mu            sync.RWMutex
	listening     bool
	ifaceName     string
	ifaceIdx      int
	localIPs      map[string]struct{}
	localMACs     map[string]struct{}
	dhcpListening bool
	hits          map[string]*Hit // key: source|ip|mac
	logs          []LogEntry
	warning       string
	lastErr       string
	cancel        context.CancelFunc
}

// NewService creates an idle discovery service.
func NewService() *Service {
	return &Service{
		hits:      make(map[string]*Hit),
		logs:      make([]LogEntry, 0, 64),
		localIPs:  make(map[string]struct{}),
		localMACs: make(map[string]struct{}),
	}
}

// Snapshot returns UI status.
func (s *Service) Snapshot() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	hits := make([]Hit, 0, len(s.hits))
	for _, h := range s.hits {
		hits = append(hits, *h)
	}
	sort.Slice(hits, func(i, j int) bool {
		return hits[i].LastSeen.After(hits[j].LastSeen)
	})
	return Status{
		Listening:     s.listening,
		InterfaceName: s.ifaceName,
		InterfaceIdx:  s.ifaceIdx,
		DHCPListening: s.dhcpListening,
		Hits:          hits,
		Logs:          append([]LogEntry(nil), s.logs...),
		Warning:       s.warning,
		Error:         s.lastErr,
	}
}

// ClearHits removes discovered entries (keeps listening state).
func (s *Service) ClearHits() Status {
	s.mu.Lock()
	s.hits = make(map[string]*Hit)
	s.mu.Unlock()
	s.log("info", "已清空发现结果")
	return s.Snapshot()
}

// Stop ends passive listen.
func (s *Service) Stop() error {
	s.mu.Lock()
	if !s.listening {
		s.mu.Unlock()
		return nil
	}
	cancel := s.cancel
	s.cancel = nil
	s.listening = false
	s.dhcpListening = false
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.log("info", "已停止被动监听")
	return nil
}

// Start begins passive listen on the named interface.
func (s *Service) Start(ifaceName string) error {
	ifaceName = strings.TrimSpace(ifaceName)
	if ifaceName == "" {
		return fmt.Errorf("请选择网卡")
	}

	list, err := dhcp.ListInterfaces()
	if err != nil {
		return err
	}
	var nic *dhcp.InterfaceInfo
	for i := range list {
		if list[i].Name == ifaceName {
			nic = &list[i]
			break
		}
	}
	if nic == nil {
		return fmt.Errorf("未找到网卡: %s", ifaceName)
	}
	if !nic.Up {
		return fmt.Errorf("网卡未连接（Down）: %s", ifaceName)
	}

	_ = s.Stop()

	localIPs := make(map[string]struct{})
	for _, ip := range nic.IPv4s {
		localIPs[ip] = struct{}{}
	}
	localMACs := map[string]struct{}{}
	if mac := normalizeMAC(nic.MAC); mac != "" {
		localMACs[mac] = struct{}{}
	}

	ctx, cancel := context.WithCancel(context.Background())

	s.mu.Lock()
	s.listening = true
	s.ifaceName = nic.Name
	s.ifaceIdx = nic.Index
	s.localIPs = localIPs
	s.localMACs = localMACs
	s.cancel = cancel
	s.warning = ""
	s.lastErr = ""
	s.dhcpListening = false
	s.mu.Unlock()

	s.log("info", fmt.Sprintf("开始被动监听 · 网卡 %s (index %d)", nic.Name, nic.Index))
	s.log("info", "请直连 BMC 管理口，然后复位/上电 BMC，等待 DHCP / SSDP / ARP 线索")

	go s.runDHCPSniff(ctx, nic)
	go s.runSSDP(ctx, nic)
	go s.runNeighborPoll(ctx, nic)

	return nil
}

func (s *Service) setDHCPListening(ok bool, warn string) {
	s.mu.Lock()
	s.dhcpListening = ok
	if warn != "" {
		s.warning = warn
	}
	s.mu.Unlock()
}

func (s *Service) log(level, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = append(s.logs, LogEntry{Time: time.Now(), Level: level, Message: msg})
	if len(s.logs) > maxLogs {
		s.logs = append([]LogEntry(nil), s.logs[len(s.logs)-maxLogs:]...)
	}
}

func (s *Service) isLocalIP(ip string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.localIPs[ip]
	return ok
}

func (s *Service) isLocalMAC(mac string) bool {
	mac = normalizeMAC(mac)
	if mac == "" {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.localMACs[mac]
	return ok
}

func (s *Service) addHit(h Hit) {
	ip := strings.TrimSpace(h.IP)
	if ip == "" || net.ParseIP(ip) == nil || net.ParseIP(ip).To4() == nil {
		return
	}
	if isIgnoredIP(ip) || s.isLocalIP(ip) {
		return
	}
	mac := normalizeMAC(h.MAC)
	if mac != "" && s.isLocalMAC(mac) {
		return
	}
	if h.Mask == "" {
		h.Mask = "255.255.255.0"
	}
	h.CIDR = inferCIDR(ip, h.Mask)
	h.Source = strings.ToLower(strings.TrimSpace(h.Source))
	if h.Source == "" {
		h.Source = "unknown"
	}
	key := h.Source + "|" + ip + "|" + mac
	now := time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.hits[key]; ok {
		existing.LastSeen = now
		if mac != "" && existing.MAC == "" {
			existing.MAC = mac
		}
		if h.Hostname != "" {
			existing.Hostname = h.Hostname
		}
		if h.Note != "" {
			existing.Note = h.Note
		}
		if h.Mask != "" {
			existing.Mask = h.Mask
			existing.CIDR = inferCIDR(ip, h.Mask)
		}
		return
	}
	h.IP = ip
	h.MAC = mac
	h.FirstSeen = now
	h.LastSeen = now
	cp := h
	s.hits[key] = &cp
	s.logs = append(s.logs, LogEntry{
		Time:    now,
		Level:   "info",
		Message: fmt.Sprintf("发现 %s · %s · 来源 %s · %s", ip, h.CIDR, h.Source, macOrDash(mac)),
	})
	if len(s.logs) > maxLogs {
		s.logs = append([]LogEntry(nil), s.logs[len(s.logs)-maxLogs:]...)
	}
}

func macOrDash(mac string) string {
	if mac == "" {
		return "-"
	}
	return mac
}

func normalizeMAC(mac string) string {
	mac = strings.TrimSpace(strings.ToLower(mac))
	mac = strings.ReplaceAll(mac, "-", ":")
	if mac == "" || mac == "00:00:00:00:00:00" {
		return ""
	}
	parts := strings.Split(mac, ":")
	if len(parts) != 6 {
		return strings.ToUpper(mac)
	}
	for i, p := range parts {
		if len(p) == 1 {
			parts[i] = "0" + p
		}
	}
	return strings.ToUpper(strings.Join(parts, ":"))
}

func isIgnoredIP(ip string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return true
	}
	v4 := parsed.To4()
	if v4 == nil {
		return true
	}
	if v4[0] == 0 || v4[0] == 127 || v4[0] >= 224 {
		return true
	}
	// link-local
	if v4[0] == 169 && v4[1] == 254 {
		return true
	}
	return false
}

func inferCIDR(ip, mask string) string {
	ip4 := net.ParseIP(ip).To4()
	m := net.IPMask(net.ParseIP(mask).To4())
	if ip4 == nil {
		return ""
	}
	if m == nil {
		m = net.CIDRMask(24, 32)
	}
	ones, bits := m.Size()
	if bits != 32 {
		ones = 24
		m = net.CIDRMask(24, 32)
	}
	network := ip4.Mask(m)
	return fmt.Sprintf("%s/%d", network.String(), ones)
}
