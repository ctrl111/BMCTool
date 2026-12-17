package dhcp

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type persistedState struct {
	Config       Config        `json:"config"`
	Leases       []Lease       `json:"leases"`
	Reservations []Reservation `json:"reservations"`
}

func (s *Service) statePath() string {
	if s.dataDir == "" {
		return ""
	}
	return filepath.Join(s.dataDir, "dhcp-state.json")
}

func (s *Service) loadState() {
	path := s.statePath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var st persistedState
	if err := json.Unmarshal(data, &st); err != nil {
		return
	}
	now := time.Now()
	leases := make(map[string]*Lease)
	for i := range st.Leases {
		l := st.Leases[i]
		if l.MAC == "" || l.IP == "" {
			continue
		}
		// Keep unexpired leases so UI and sticky assignment survive restart.
		if !l.ExpireAt.IsZero() && l.ExpireAt.Before(now) {
			continue
		}
		if l.Status == "" {
			l.Status = "离线"
		}
		key := normalizeMAC(l.MAC)
		if key == "" {
			key = strings.TrimSpace(l.MAC)
		}
		l.MAC = key
		cp := l
		leases[key] = &cp
	}
	reserves := make(map[string]*Reservation)
	for i := range st.Reservations {
		r := st.Reservations[i]
		mac := normalizeMAC(r.MAC)
		ip := net.ParseIP(strings.TrimSpace(r.IP))
		if mac == "" || ip == nil || ip.To4() == nil {
			continue
		}
		r.MAC = mac
		r.IP = ip.To4().String()
		cp := r
		reserves[mac] = &cp
	}
	s.mu.Lock()
	if st.Config.InterfaceName != "" {
		s.cfg = alignPoolToHost(st.Config, false)
	}
	s.leases = leases
	s.reserves = reserves
	s.mu.Unlock()
	if len(leases) > 0 {
		s.log("info", "已恢复历史租约 "+strconv.Itoa(len(leases))+" 条")
	}
	if len(reserves) > 0 {
		s.log("info", "已恢复地址保留 "+strconv.Itoa(len(reserves))+" 条")
	}
}

func (s *Service) saveStateLocked() {
	path := s.statePath()
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	leases := make([]Lease, 0, len(s.leases))
	for _, l := range s.leases {
		leases = append(leases, *l)
	}
	reserves := make([]Reservation, 0, len(s.reserves))
	for _, r := range s.reserves {
		reserves = append(reserves, *r)
	}
	st := persistedState{Config: s.cfg, Leases: leases, Reservations: reserves}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}
