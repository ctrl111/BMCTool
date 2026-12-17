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
	// Keep user pool when already in the same subnet; only rewrite if it drifted.
	before := cfg.PoolStart + "-" + cfg.PoolEnd
	cfg = alignPoolToHost(cfg, false)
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
	go s.leaseWatchLoop(runCtx)
	// One full pool scan on start so the lease table is populated without a manual click.
	go func() {
		scanCtx, cancel := context.WithTimeout(runCtx, 90*time.Second)
		defer cancel()
		if _, err := s.ScanPool(scanCtx); err != nil && runCtx.Err() == nil {
			s.log("warn", "启动后自动扫描失败: "+err.Error())
		}
	}()
	_ = ctx
	return nil
}

// leaseWatchLoop periodically pings known leases and updates 在线/离线.
func (s *Service) leaseWatchLoop(ctx context.Context) {
	// First check soon after start so UI reflects cable state quickly.
	t := time.NewTimer(3 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_, _ = s.RefreshLeaseLiveness(ctx)
			t.Reset(5 * time.Second)
		}
	}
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
	key := normalizeMAC(l.MAC)
	if key == "" {
		key = strings.TrimSpace(l.MAC)
	}
	l.MAC = key
	cp := l
	s.leases[key] = &cp
	s.saveStateLocked()
}

// ScanPool pings the configured address pool, merges live hosts into leases,
// and marks unreachable existing leases as 离线.
func (s *Service) ScanPool(ctx context.Context) (Status, error) {
	cfg := s.getConfig()
	startIP, endIP, err := scanRangeFromConfig(cfg)
	if err != nil {
		return Status{}, err
	}
	start := ipToUint(startIP)
	end := ipToUint(endIP)
	s.log("info", fmt.Sprintf("开始扫描地址池 %s - %s …", startIP, endIP))
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
	}
	found := probePoolIPs(ctx, cfg.IPv4, start, end)
	aliveIP := make(map[string]Lease, len(found))
	for _, l := range found {
		aliveIP[l.IP] = l
	}

	s.mu.Lock()
	hours := cfg.LeaseHours
	if hours <= 0 {
		hours = 24
	}
	expire := time.Now().Add(time.Duration(hours) * time.Hour)
	online, offline := 0, 0

	for _, lease := range s.leases {
		if hit, ok := aliveIP[lease.IP]; ok {
			lease.Status = "在线"
			if hit.MAC != "" && !strings.HasPrefix(hit.MAC, "unknown/") {
				// Prefer ARP MAC when our key was synthetic.
				if strings.HasPrefix(lease.MAC, "unknown/") {
					lease.MAC = normalizeMAC(hit.MAC)
				}
				lease.Vendor = guessVendor(lease.MAC)
			}
			lease.ExpireAt = expire
			online++
			delete(aliveIP, lease.IP)
			continue
		}
		// Offer not yet accepted — don't mark offline until BMC has had time to REQUEST.
		if lease.Status == "提供中" {
			continue
		}
		if lease.Status != "离线" {
			lease.Status = "离线"
			offline++
		}
	}

	for _, l := range aliveIP {
		key := normalizeMAC(l.MAC)
		if key == "" {
			key = strings.TrimSpace(l.MAC)
		}
		l.MAC = key
		l.Status = "在线"
		l.ExpireAt = expire
		cp := l
		s.leases[key] = &cp
		online++
	}
	s.saveStateLocked()
	s.mu.Unlock()
	s.log("info", fmt.Sprintf("扫描完成：在线 %d，新标记离线 %d（拔线设备会显示离线，租约记录仍保留）", online, offline))
	return s.Snapshot(), nil
}

// RefreshLeaseLiveness pings known lease IPs only and updates 在线/离线 status.
func (s *Service) RefreshLeaseLiveness(ctx context.Context) (Status, error) {
	cfg := s.getConfig()
	s.mu.RLock()
	targets := make([]string, 0, len(s.leases))
	for _, l := range s.leases {
		if l == nil || l.IP == "" || l.Status == "提供中" {
			continue
		}
		targets = append(targets, l.IP)
	}
	source := cfg.IPv4
	s.mu.RUnlock()
	if len(targets) == 0 {
		return s.Snapshot(), nil
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
	}

	alive := probeIPList(ctx, source, targets)
	s.mu.Lock()
	changed := 0
	for _, l := range s.leases {
		if l == nil || l.Status == "提供中" {
			continue
		}
		want := "离线"
		if alive[l.IP] {
			want = "在线"
		}
		if l.Status != want {
			l.Status = want
			changed++
		}
	}
	if changed > 0 {
		s.saveStateLocked()
	}
	s.mu.Unlock()
	if changed > 0 {
		s.log("info", fmt.Sprintf("租约连通性已更新：%d 条状态变化", changed))
	}
	return s.Snapshot(), nil
}

// DeleteLease removes a lease by MAC so the IP can be reassigned.
func (s *Service) DeleteLease(mac string) error {
	mac = normalizeMAC(mac)
	if mac == "" {
		return fmt.Errorf("MAC 不能为空")
	}
	s.mu.Lock()
	l, ok := s.leases[mac]
	if !ok {
		for k, v := range s.leases {
			if normalizeMAC(k) == mac || strings.EqualFold(k, mac) {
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
	s.log("info", fmt.Sprintf("已清除租约记录 %s (%s)。BMC 不会自动 DISCOVER，请拔插网线/重启 BMC 后才会重新申请；若设备仍在线可「扫描地址池」", ip, mac))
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

// scanRangeFromConfig returns the IP range to probe for online hosts.
// Prefer configured poolStart/poolEnd; if missing/invalid, use subnet usable range (.1–.254 on /24).
func scanRangeFromConfig(cfg Config) (start, end net.IP, err error) {
	ps := net.ParseIP(cfg.PoolStart).To4()
	pe := net.ParseIP(cfg.PoolEnd).To4()
	host := net.ParseIP(cfg.IPv4).To4()
	maskIP := net.ParseIP(cfg.SubnetMask).To4()
	if ps != nil && pe != nil {
		su, eu := ipToUint(ps), ipToUint(pe)
		if su != 0 && eu != 0 && eu >= su {
			if host == nil || maskIP == nil {
				return append(net.IP(nil), ps...), append(net.IP(nil), pe...), nil
			}
			mask := net.IPMask(maskIP)
			if sameSubnet4(host, ps, mask) && sameSubnet4(host, pe, mask) {
				return append(net.IP(nil), ps...), append(net.IP(nil), pe...), nil
			}
		}
	}
	if host == nil || maskIP == nil {
		return nil, nil, fmt.Errorf("地址池无效，且无法根据本机 IP 推导扫描范围")
	}
	mask := net.IPMask(maskIP)
	network := ipToUint(host.Mask(mask))
	bcast := network | ^ipToUint(net.IP(mask).To4())
	first := network + 1
	last := bcast - 1
	if last < first {
		return nil, nil, fmt.Errorf("无法推导扫描范围")
	}
	return uintToIP(first), uintToIP(last), nil
}

// alignPoolToHost ensures poolStart/poolEnd sit in the same subnet as IPv4.
// When force is true, always rewrite to the suggested BMC range.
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

	// Match reference DHCP tool: allocate from 本机IP+1 through last usable (.254 on /24).
	s := hostU + 1
	if s < first || s > last {
		s = first
		if s == hostU {
			s++
		}
	}
	if s > last {
		return nil, nil, false
	}
	e := last
	if e == hostU {
		e--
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
