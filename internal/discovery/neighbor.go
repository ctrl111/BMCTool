package discovery

import (
	"context"
	"fmt"
	"time"

	"github.com/bmctool/bmctool/internal/dhcp"
)

type neighborEntry struct {
	IP    string
	MAC   string
	Index int
}

func (s *Service) runNeighborPoll(ctx context.Context, nic *dhcp.InterfaceInfo) {
	s.log("info", fmt.Sprintf("ARP/邻居表轮询已开启 · 接口 index %d", nic.Index))
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	// Immediate first pass.
	s.pollNeighbors(nic.Index)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.pollNeighbors(nic.Index)
		}
	}
}

func (s *Service) pollNeighbors(ifIndex int) {
	entries, err := listNeighbors(ifIndex)
	if err != nil {
		s.log("warn", fmt.Sprintf("读取邻居表失败: %v", err))
		return
	}
	for _, e := range entries {
		s.addHit(Hit{
			IP:     e.IP,
			MAC:    e.MAC,
			Source: "arp",
			Note:   "本机 ARP/邻居表",
		})
	}
}
