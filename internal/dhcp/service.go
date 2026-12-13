package dhcp

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// Service owns DHCP runtime state for the local toolbox.
type Service struct {
	mu       sync.RWMutex
	cfg      Config
	running  bool
	leases   map[string]*Lease        // key: mac
	reserves map[string]*Reservation  // key: normalized mac
	logs     []LogEntry
	cancel   context.CancelFunc
	server   *Server
	dataDir  string
}

// NewService creates a DHCP service with defaults.
// dataDir is used to persist leases/config across app restarts (empty = memory only).
func NewService(dataDir string) *Service {
	s := &Service{
		cfg:      DefaultConfig(),
		leases:   make(map[string]*Lease),
		reserves: make(map[string]*Reservation),
		logs:     make([]LogEntry, 0, 256),
		dataDir:  dataDir,
	}
	s.loadState()
	return s
}

// Snapshot returns UI status.
func (s *Service) Snapshot() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	leases := make([]Lease, 0, len(s.leases))
	for _, l := range s.leases {
		leases = append(leases, *l)
	}
	reserves := make([]Reservation, 0, len(s.reserves))
	for _, r := range s.reserves {
		reserves = append(reserves, *r)
	}
	logs := append([]LogEntry(nil), s.logs...)
	return Status{
		Running:      s.running,
		Config:       s.cfg,
		Leases:       leases,
		Reservations: reserves,
		Logs:         logs,
	}
}

func (s *Service) getConfig() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// UpdateConfig saves config (does not start service).
func (s *Service) UpdateConfig(cfg Config) error {
	cfg = alignPoolToHost(cfg, false)
	if err := validateConfig(cfg); err != nil {
		return err
	}
	s.mu.Lock()
	s.cfg = cfg
	s.saveStateLocked()
	s.mu.Unlock()
	s.log("info", "配置已更新")
	return nil
}

// ApplyAndMaybeStart configures NIC IP then optionally starts DHCP.
func (s *Service) ApplyAndMaybeStart(ctx context.Context, cfg Config) error {
	// Always realign pool to local IPv4 subnet when applying NIC settings.
	before := cfg.PoolStart + "-" + cfg.PoolEnd
	cfg = alignPoolToHost(cfg, true)
	if err := validateConfig(cfg); err != nil {
		return err
	}
	if before != cfg.PoolStart+"-"+cfg.PoolEnd {
		s.log("info", fmt.Sprintf("地址池已按本机网段更新: %s ~ %s", cfg.PoolStart, cfg.PoolEnd))
	}

	s.mu.Lock()
	s.cfg = cfg
	s.saveStateLocked()
	s.mu.Unlock()

	s.log("info", fmt.Sprintf("应用网卡配置: %s -> %s/%s", cfg.InterfaceName, cfg.IPv4, cfg.SubnetMask))
	if err := ApplyInterfaceIPv4(cfg.InterfaceName, cfg.IPv4, cfg.SubnetMask, cfg.Gateway); err != nil {
		s.log("error", "网卡 IP 配置失败: "+err.Error())
		return fmt.Errorf("网卡配置失败: %w", err)
	}
	s.log("info", "网卡 IP 配置成功并已校验")
	// Give Windows a moment to finish attaching the IPv4 before bind.
	time.Sleep(400 * time.Millisecond)

	if cfg.AutoStart {
		// Restart cleanly so re-apply after crash/restart does not hit "already running".
		_ = s.Stop()
		// Windows may keep UDP 67 briefly after Close; retry bind a few times.
		var err error
		for i := 0; i < 5; i++ {
			if i > 0 {
				time.Sleep(300 * time.Millisecond)
			}
			err = s.Start(ctx)
			if err == nil {
				break
			}
			if !isAddrInUse(err) {
				break
			}
			_ = s.Stop()
		}
		if err != nil {
			msg := err.Error()
			if isAddrInUse(err) {
				msg += "。UDP 67 已被占用：请关闭其它 BMCTool 窗口，并在 VMware「虚拟网络编辑器」中关闭 VMnet1 的本地 DHCP"
			}
			s.log("warn", "网卡已配置，但 DHCP 启动失败: "+msg)
			return fmt.Errorf("网卡已配置成功，但 DHCP 启动失败: %w", err)
		}
	}
	return nil
}

// Start launches the DHCP server.
func (s *Service) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return fmt.Errorf("DHCP 服务已在运行")
	}
	cfg := alignPoolToHost(s.cfg, false)
	s.cfg = cfg
	s.mu.Unlock()

	if err := validateConfig(cfg); err != nil {
		return err
	}

	runCtx, cancel := context.WithCancel(context.Background())
	srv, err := NewServer(cfg, s)
	if err != nil {
		cancel()
		s.log("error", "启动失败: "+err.Error())
		return err
	}
	if err := srv.Start(runCtx); err != nil {
		cancel()
		msg := err.Error()
		if isAddrInUse(err) {
			msg += "。请只保留一个 BMCTool，并关闭 VMware VMnet1 本地 DHCP"
		} else {
			msg += "（UDP 67 通常需要管理员权限）"
		}
		s.log("error", "监听失败: "+msg)
		return err
	}

	s.mu.Lock()
	s.server = srv
	s.cancel = cancel
	s.running = true
	s.mu.Unlock()

	s.log("info", fmt.Sprintf("DHCP 服务已启动，监听 %s（池 %s - %s）", cfg.IPv4, cfg.PoolStart, cfg.PoolEnd))
	go func() {
		<-runCtx.Done()
	}()
	_ = ctx
	return nil
}

// Stop stops the DHCP server.
func (s *Service) Stop() error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return fmt.Errorf("DHCP 服务未运行")
	}
	cancel := s.cancel
	srv := s.server
	s.running = false
	s.cancel = nil
	s.server = nil
	s.saveStateLocked()
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if srv != nil {
		_ = srv.Close()
	}
	s.log("info", "DHCP 服务已停止")
	return nil
}

func (s *Service) upsertLease(l Lease) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := l.MAC
	cp := l
	s.leases[key] = &cp
	s.saveStateLocked()
}

// ScanPool pings the configured address pool and rebuilds leases for live hosts (via ARP).
func (s *Service) ScanPool(ctx context.Context) (Status, error) {
	cfg := s.getConfig()
	if err := validateConfig(cfg); err != nil {
		return Status{}, err
	}
	start := ipToUint(net.ParseIP(cfg.PoolStart).To4())
	end := ipToUint(net.ParseIP(cfg.PoolEnd).To4())
	if start == 0 || end == 0 || end < start {
		return Status{}, fmt.Errorf("地址池无效")
	}
	s.log("info", fmt.Sprintf("开始扫描地址池 %s - %s …", cfg.PoolStart, cfg.PoolEnd))
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
	}
	found := probePoolIPs(ctx, cfg.IPv4, start, end)
	s.mu.Lock()
	for i := range found {
		l := found[i]
		hours := cfg.LeaseHours
		if hours <= 0 {
			hours = 24
		}
		l.ExpireAt = time.Now().Add(time.Duration(hours) * time.Hour)
		cp := l
		s.leases[l.MAC] = &cp
	}
	s.saveStateLocked()
	s.mu.Unlock()
	s.log("info", fmt.Sprintf("扫描完成，发现 %d 台在线设备并已写入租约列表", len(found)))
	return s.Snapshot(), nil
}

// DeleteLease removes a lease by MAC so the IP can be reassigned.
func (s *Service) DeleteLease(mac string) error {
	mac = strings.TrimSpace(mac)
	if mac == "" {
		return fmt.Errorf("MAC 不能为空")
	}
	s.mu.Lock()
	l, ok := s.leases[mac]
	if !ok {
		for k, v := range s.leases {
			if strings.EqualFold(k, mac) {
				l, ok = v, true
				mac = k
				break
			}
		}
	}
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("未找到租约: %s", mac)
	}
	ip := l.IP
	delete(s.leases, mac)
	s.saveStateLocked()
	s.mu.Unlock()
	s.log("info", fmt.Sprintf("已删除租约 %s (%s)，地址可重新分配", ip, mac))
	return nil
}

func normalizeMAC(mac string) string {
	mac = strings.ToLower(strings.TrimSpace(mac))
	mac = strings.ReplaceAll(mac, "-", ":")
	return mac
}

// ReservedIPFor returns the static IP for MAC when address reservation is enabled.
func (s *Service) ReservedIPFor(mac string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.cfg.EnableReserve {
		return "", false
	}
	r, ok := s.reserves[normalizeMAC(mac)]
	if !ok || r == nil || r.IP == "" {
		return "", false
	}
	return r.IP, true
}

// UpsertReservation adds or updates a MAC→IP reservation.
func (s *Service) UpsertReservation(r Reservation) error {
	mac := normalizeMAC(r.MAC)
	ip := net.ParseIP(strings.TrimSpace(r.IP))
	if mac == "" || strings.Count(mac, ":") != 5 {
		return fmt.Errorf("MAC 无效，示例 00:0c:29:a6:fe:d1")
	}
	if ip == nil || ip.To4() == nil {
		return fmt.Errorf("保留 IP 无效")
	}
	ip4 := ip.To4().String()

	s.mu.Lock()
	cfg := s.cfg
	start := ipToUint(net.ParseIP(cfg.PoolStart).To4())
	end := ipToUint(net.ParseIP(cfg.PoolEnd).To4())
	v := ipToUint(ip.To4())
	if start == 0 || end == 0 || v < start || v > end {
		s.mu.Unlock()
		return fmt.Errorf("保留 IP 必须在地址池 %s - %s 内", cfg.PoolStart, cfg.PoolEnd)
	}
	for k, ex := range s.reserves {
		if k != mac && ex.IP == ip4 {
			s.mu.Unlock()
			return fmt.Errorf("IP %s 已绑定到 %s", ip4, ex.MAC)
		}
	}
	cp := Reservation{MAC: mac, IP: ip4, Note: strings.TrimSpace(r.Note)}
	s.reserves[mac] = &cp
	s.saveStateLocked()
	s.mu.Unlock()
	s.log("info", fmt.Sprintf("地址保留: %s -> %s", mac, ip4))
	return nil
}

// DeleteReservation removes a MAC→IP reservation.
func (s *Service) DeleteReservation(mac string) error {
	mac = normalizeMAC(mac)
	if mac == "" {
		return fmt.Errorf("MAC 不能为空")
	}
	s.mu.Lock()
	if _, ok := s.reserves[mac]; !ok {
		s.mu.Unlock()
		return fmt.Errorf("未找到保留项: %s", mac)
	}
	delete(s.reserves, mac)
	s.saveStateLocked()
	s.mu.Unlock()
	s.log("info", "已删除地址保留 "+mac)
	return nil
}

func (s *Service) listLeasesLocked() []Lease {
	out := make([]Lease, 0, len(s.leases))
	for _, l := range s.leases {
		out = append(out, *l)
	}
	return out
}

func (s *Service) log(level, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = append(s.logs, LogEntry{Time: time.Now(), Level: level, Message: msg})
	if len(s.logs) > 500 {
		s.logs = s.logs[len(s.logs)-500:]
	}
}

// ClearLogs drops in-memory service logs.
func (s *Service) ClearLogs() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = s.logs[:0]
}

// Log is exported for server callbacks.
func (s *Service) Log(level, msg string) { s.log(level, msg) }

func isAddrInUse(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "only one usage") ||
		strings.Contains(msg, "address already in use") ||
		strings.Contains(msg, "bind:")
}

func validateConfig(cfg Config) error {
	if cfg.InterfaceName == "" {
		return fmt.Errorf("请选择网卡")
	}
	if net.ParseIP(cfg.IPv4) == nil || net.ParseIP(cfg.IPv4).To4() == nil {
		return fmt.Errorf("本机 IPv4 无效")
	}
	if net.ParseIP(cfg.SubnetMask) == nil || net.ParseIP(cfg.SubnetMask).To4() == nil {
		return fmt.Errorf("子网掩码无效")
	}
	if net.ParseIP(cfg.PoolStart) == nil || net.ParseIP(cfg.PoolEnd) == nil {
		return fmt.Errorf("地址池起止 IP 无效")
	}
	start := ipToUint(net.ParseIP(cfg.PoolStart).To4())
	end := ipToUint(net.ParseIP(cfg.PoolEnd).To4())
	if start == 0 || end == 0 || end < start {
		return fmt.Errorf("地址池范围无效")
	}
	return nil
}

// alignPoolToHost ensures poolStart/poolEnd sit in the same subnet as IPv4.
// When force is true (apply NIC), always rewrite to the suggested BMC range.
func alignPoolToHost(cfg Config, force bool) Config {
	host := net.ParseIP(cfg.IPv4).To4()
	maskIP := net.ParseIP(cfg.SubnetMask).To4()
	if host == nil || maskIP == nil {
		return cfg
	}
	mask := net.IPMask(maskIP)
	if !force {
		ps := net.ParseIP(cfg.PoolStart).To4()
		pe := net.ParseIP(cfg.PoolEnd).To4()
		if ps != nil && pe != nil && sameSubnet4(host, ps, mask) && sameSubnet4(host, pe, mask) {
			return cfg
		}
	}
	start, end, ok := suggestPoolIPs(host, mask)
	if !ok {
		return cfg
	}
	cfg.PoolStart = start.String()
	cfg.PoolEnd = end.String()
	return cfg
}

func sameSubnet4(a, b net.IP, mask net.IPMask) bool {
	a4, b4 := a.To4(), b.To4()
	if a4 == nil || b4 == nil || len(mask) < 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		if a4[i]&mask[i] != b4[i]&mask[i] {
			return false
		}
	}
	return true
}

func suggestPoolIPs(host net.IP, mask net.IPMask) (start, end net.IP, ok bool) {
	host = host.To4()
	if host == nil || len(mask) < 4 {
		return nil, nil, false
	}
	network := ipToUint(host.Mask(mask))
	bcast := network | ^ipToUint(net.IP(mask).To4())
	first := network + 1
	last := bcast - 1
	if last < first {
		return nil, nil, false
	}
	hostU := ipToUint(host)

	// Prefer .100–.199 within the subnet (common BMC lab range).
	s := network + 100
	e := network + 199
	if s < first || s > last || s == hostU {
		s = hostU + 1
		if s < first || s > last {
			s = first
			if s == hostU {
				s++
			}
		}
	}
	if s > last || s == hostU {
		return nil, nil, false
	}
	if e < s || e > last || e == hostU {
		e = s + 99
		if e > last {
			e = last
		}
	}
	if hostU > s && hostU <= e {
		e = hostU - 1
	}
	if e < s {
		return nil, nil, false
	}
	return uintToIP(s), uintToIP(e), true
}

func ipToUint(ip net.IP) uint32 {
	if ip == nil || len(ip) < 4 {
		return 0
	}
	return uint32(ip[0])<<24 | uint32(ip[1])<<16 | uint32(ip[2])<<8 | uint32(ip[3])
}

func uintToIP(v uint32) net.IP {
	return net.IPv4(byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}
