//go:build !windows

package discovery

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func listNeighbors(ifIndex int) ([]neighborEntry, error) {
	_ = ifIndex
	f, err := os.Open("/proc/net/arp")
	if err != nil {
		return nil, fmt.Errorf("读取 ARP 表失败: %w", err)
	}
	defer f.Close()

	out := make([]neighborEntry, 0, 32)
	sc := bufio.NewScanner(f)
	first := true
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if first {
			first = false
			continue // header
		}
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		ip := fields[0]
		mac := fields[3]
		if mac == "00:00:00:00:00:00" {
			continue
		}
		out = append(out, neighborEntry{IP: ip, MAC: mac})
	}
	return out, sc.Err()
}
