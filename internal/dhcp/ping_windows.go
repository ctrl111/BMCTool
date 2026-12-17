//go:build windows

package dhcp

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Ping runs Windows ping.exe against target, bound to source IPv4 when provided.
func Ping(ctx context.Context, target, source string) (*PingResult, error) {
	target = strings.TrimSpace(target)
	source = strings.TrimSpace(source)
	if target == "" {
		return nil, fmt.Errorf("请输入目标 IP")
	}
	if source == "" {
		return nil, fmt.Errorf("请先选择网卡并配置本机 IPv4（Ping 将绑定该地址）")
	}
	if ip := net.ParseIP(source); ip == nil || ip.To4() == nil {
		return nil, fmt.Errorf("本机源地址无效: %s", source)
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
	}
	// -S binds ICMP echo to the given local IPv4 (selected NIC).
	cmd := exec.CommandContext(ctx, "ping", "-n", "4", "-w", "1000", "-S", source, target)
	hideWindow(cmd)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	_ = cmd.Run()
	raw := decodePingOutput(buf.Bytes())
	res := &PingResult{Target: target, Source: source, Raw: raw}
	parsePingStats(raw, res)

	// Fallback: Chinese/English stats often fail if locale text differs;
	// reply lines with TTL= are unambiguous success markers.
	if res.Received == 0 {
		replies := regexp.MustCompile(`(?i)TTL=\d+`).FindAllStringIndex(raw, -1)
		if n := len(replies); n > 0 {
			res.Received = n
			res.Sent = 4
			if res.Sent < res.Received {
				res.Sent = res.Received
			}
			res.LossPct = (res.Sent - res.Received) * 100 / res.Sent
			if times := regexp.MustCompile(`(?i)[=<](\d+)\s*ms`).FindAllStringSubmatch(raw, -1); len(times) > 0 {
				sum := 0
				for _, m := range times {
					v, _ := strconv.Atoi(m[1])
					sum += v
				}
				res.AvgMs = sum / len(times)
			}
		}
	}

	res.OK = res.Received > 0 && res.LossPct < 100
	if res.OK {
		res.Summary = fmt.Sprintf("Ping 成功 · 源 %s · 发送 %d / 接收 %d · 丢失 %d%% · 平均 %dms",
			source, res.Sent, res.Received, res.LossPct, res.AvgMs)
	} else {
		res.Summary = fmt.Sprintf("Ping 失败 · 源 %s（请确认目标在该网卡网段可达）", source)
	}
	return res, nil
}

func decodePingOutput(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if utf8.Valid(b) {
		s := string(b)
		if strings.Contains(s, "已发送") || strings.Contains(s, "Sent") || strings.Contains(s, "TTL=") {
			return s
		}
	}
	if decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(b); err == nil && utf8.Valid(decoded) {
		return string(decoded)
	}
	return string(b)
}

func parsePingStats(raw string, res *PingResult) {
	reStat := regexp.MustCompile(`已发送\s*=\s*(\d+).*已接收\s*=\s*(\d+).*丢失\s*=\s*(\d+).*?\((\d+)%`)
	if m := reStat.FindStringSubmatch(raw); len(m) == 5 {
		res.Sent, _ = strconv.Atoi(m[1])
		res.Received, _ = strconv.Atoi(m[2])
		res.LossPct, _ = strconv.Atoi(m[4])
	} else {
		reEn := regexp.MustCompile(`(?is)Sent\s*=\s*(\d+).*Received\s*=\s*(\d+).*Lost\s*=\s*(\d+).*?\((\d+)%`)
		if m := reEn.FindStringSubmatch(raw); len(m) == 5 {
			res.Sent, _ = strconv.Atoi(m[1])
			res.Received, _ = strconv.Atoi(m[2])
			res.LossPct, _ = strconv.Atoi(m[4])
		}
	}
	reAvg := regexp.MustCompile(`平均\s*=\s*(\d+)\s*ms`)
	if m := reAvg.FindStringSubmatch(raw); len(m) == 2 {
		res.AvgMs, _ = strconv.Atoi(m[1])
		return
	}
	reAvgEn := regexp.MustCompile(`(?i)Average\s*=\s*(\d+)\s*ms`)
	if m := reAvgEn.FindStringSubmatch(raw); len(m) == 2 {
		res.AvgMs, _ = strconv.Atoi(m[1])
	}
}
