//go:build !windows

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
)

// Ping runs ping against target, bound to source IPv4 when provided.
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
	cmd := exec.CommandContext(ctx, "ping", "-c", "4", "-W", "1", "-I", source, target)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	_ = cmd.Run()
	raw := buf.String()
	res := &PingResult{Target: target, Source: source, Raw: raw}
	re := regexp.MustCompile(`(\d+)\s+packets transmitted,\s+(\d+)\s+.*?received.*?(\d+)%\s+packet loss`)
	if m := re.FindStringSubmatch(raw); len(m) == 4 {
		res.Sent, _ = strconv.Atoi(m[1])
		res.Received, _ = strconv.Atoi(m[2])
		res.LossPct, _ = strconv.Atoi(m[3])
	}
	reAvg := regexp.MustCompile(`rtt min/avg/max/[^=]+=\s*[\d.]+/([\d.]+)`)
	if m := reAvg.FindStringSubmatch(raw); len(m) == 2 {
		if f, err := strconv.ParseFloat(m[1], 64); err == nil {
			res.AvgMs = int(f + 0.5)
		}
	}
	res.OK = res.Received > 0
	if res.OK {
		res.Summary = fmt.Sprintf("Ping 成功 · 源 %s · 发送 %d / 接收 %d · 丢失 %d%% · 平均 %dms",
			source, res.Sent, res.Received, res.LossPct, res.AvgMs)
	} else {
		res.Summary = fmt.Sprintf("Ping 失败 · 源 %s（请确认目标在该网卡网段可达）", source)
	}
	return res, nil
}
