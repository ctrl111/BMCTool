//go:build windows

package dhcp

import (
	"fmt"
	"os/exec"
)

// Same approach as the reference “DHCP服务器” tool (易语言):
// auto-open Windows Firewall inbound UDP 67 so DISCOVER can reach us.
const firewallRuleName = "BMCTool-DHCP-IN"

func ensureDHCPFirewall() error {
	del := exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+firewallRuleName)
	hideWindow(del)
	_ = del.Run()

	add := exec.Command(
		"netsh", "advfirewall", "firewall", "add", "rule",
		"name="+firewallRuleName,
		"dir=in",
		"action=allow",
		"protocol=UDP",
		"localport=67",
		"profile=any",
		"enable=yes",
		"description=Allow BMCTool DHCP server (UDP 67)",
	)
	hideWindow(add)
	out, err := add.CombinedOutput()
	if err != nil {
		return fmt.Errorf("添加防火墙规则失败: %w (%s)", err, truncateOut(out))
	}
	return nil
}

func truncateOut(b []byte) string {
	s := string(b)
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}
