//go:build windows

package dhcp

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

var reARPLine = regexp.MustCompile(`(?i)(\d+\.\d+\.\d+\.\d+)\s+([0-9a-f]{2}[-:][0-9a-f]{2}[-:][0-9a-f]{2}[-:][0-9a-f]{2}[-:][0-9a-f]{2}[-:][0-9a-f]{2})`)

func pingOnce(ctx context.Context, target, source string) bool {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
	}
	args := []string{"-n", "1", "-w", "400"}
	if source != "" {
		args = append(args, "-S", source)
	}
	args = append(args, target)
	cmd := exec.CommandContext(ctx, "ping", args...)
	hideWindow(cmd)
	var buf strings.Builder
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	_ = cmd.Run()
	out := strings.ToLower(buf.String())
	return strings.Contains(out, "ttl=") || strings.Contains(out, "时间=") || strings.Contains(out, "time=")
}

func readARPTable() map[string]string {
	cmd := exec.Command("arp", "-a")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return map[string]string{}
	}
	text := string(out)
	if decoded, err := simplifiedChineseBytes(out); err == nil {
		text = decoded
	}
	res := map[string]string{}
	for _, m := range reARPLine.FindAllStringSubmatch(text, -1) {
		ip := m[1]
		mac := strings.ToLower(strings.ReplaceAll(m[2], "-", ":"))
		if strings.HasPrefix(mac, "ff:ff:ff") || mac == "00:00:00:00:00:00" {
			continue
		}
		res[ip] = mac
	}
	return res
}

func simplifiedChineseBytes(b []byte) (string, error) {
	// reuse GBK decode path from ping when needed; arp output is often OEM/GBK on Chinese Windows
	if len(b) == 0 {
		return "", nil
	}
	return decodePingOutput(b), nil
}

// probeIPList pings specific IPs concurrently; result map IP → reachable.
func probeIPList(ctx context.Context, source string, ips []string) map[string]bool {
	out := make(map[string]bool, len(ips))
	if len(ips) == 0 {
		return out
	}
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

// probePoolIPs pings pool addresses and resolves MACs via ARP.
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
			// trigger ARP populate then retry once
			_ = pingOnce(ctx, ip, source)
			time.Sleep(50 * time.Millisecond)
			arp = readARPTable()
			mac = arp[ip]
		}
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
