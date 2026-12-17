//go:build !windows

package dhcp

import (
	"context"
	"net"
	"os/exec"
	"strings"
	"sync"
	"time"
)

func pingOnce(ctx context.Context, target, _ string) bool {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "ping", "-c", "1", "-W", "1", target)
	out, _ := cmd.CombinedOutput()
	s := strings.ToLower(string(out))
	return strings.Contains(s, "ttl=")
}

func readARPTable() map[string]string {
	cmd := exec.Command("ip", "neigh")
	out, err := cmd.Output()
	if err != nil {
		cmd = exec.Command("arp", "-an")
		out, err = cmd.Output()
		if err != nil {
			return map[string]string{}
		}
	}
	res := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		var ip, mac string
		for _, f := range fields {
			if net.ParseIP(f) != nil && net.ParseIP(f).To4() != nil {
				ip = f
			}
			if strings.Count(f, ":") == 5 {
				mac = strings.ToLower(f)
			}
		}
		if ip != "" && mac != "" && mac != "00:00:00:00:00:00" {
			res[ip] = mac
		}
	}
	return res
}

func probeIPList(ctx context.Context, source string, ips []string) map[string]bool {
	out := make(map[string]bool, len(ips))
	type hit struct {
		ip string
		ok bool
	}
	ch := make(chan hit, len(ips))
	sem := make(chan struct{}, 24)
	var wg sync.WaitGroup
	for _, ip := range ips {
		ip := ip
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			cctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
			ok := pingOnce(cctx, ip, source)
			cancel()
			ch <- hit{ip: ip, ok: ok}
		}()
	}
	go func() {
		wg.Wait()
		close(ch)
	}()
	for h := range ch {
		out[h.ip] = h.ok
	}
	return out
}

func probePoolIPs(ctx context.Context, source string, start, end uint32) []Lease {
	if end < start {
		return nil
	}
	if end-start > 128 {
		end = start + 128
	}
	type hit struct {
		ip string
		ok bool
	}
	ch := make(chan hit, 32)
	sem := make(chan struct{}, 24)
	var wg sync.WaitGroup
	for v := start; v <= end; v++ {
		ip := uintToIP(v).String()
		wg.Add(1)
		go func(ip string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			cctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
			ok := pingOnce(cctx, ip, source)
			cancel()
			ch <- hit{ip: ip, ok: ok}
		}(ip)
	}
	go func() {
		wg.Wait()
		close(ch)
	}()
	alive := make([]string, 0)
	for h := range ch {
		if h.ok {
			alive = append(alive, h.ip)
		}
	}
	arp := readARPTable()
	now := time.Now()
	out := make([]Lease, 0, len(alive))
	for _, ip := range alive {
		mac := arp[ip]
		if mac == "" {
			mac = "unknown/" + ip
		}
		out = append(out, Lease{
			IP:       ip,
			MAC:      mac,
			Hostname: "-",
			Vendor:   guessVendor(mac),
			Status:   "在线",
			ExpireAt: now.Add(24 * time.Hour),
		})
	}
	return out
}
