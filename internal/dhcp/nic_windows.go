//go:build windows

package dhcp

import (
	"fmt"
	"net"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
}

// ApplyInterfaceIPv4 sets a static IPv4 on the given Windows adapter alias
// (friendly name, e.g. "WLAN", "以太网 2"). Requires administrator privileges.
func ApplyInterfaceIPv4(name, ipv4, mask, gateway string) error {
	name = strings.TrimSpace(name)
	ipv4 = strings.TrimSpace(ipv4)
	mask = strings.TrimSpace(mask)
	gateway = strings.TrimSpace(gateway)

	if name == "" {
		return fmt.Errorf("网卡名称为空")
	}
	if net.ParseIP(ipv4) == nil || net.ParseIP(ipv4).To4() == nil {
		return fmt.Errorf("本机 IPv4 无效: %s", ipv4)
	}
	if net.ParseIP(mask) == nil || net.ParseIP(mask).To4() == nil {
		return fmt.Errorf("子网掩码无效: %s", mask)
	}
	if gateway != "" && (net.ParseIP(gateway) == nil || net.ParseIP(gateway).To4() == nil) {
		return fmt.Errorf("默认网关无效: %s", gateway)
	}
	prefix, err := maskToPrefix(mask)
	if err != nil {
		return err
	}

	// 1) Prefer PowerShell (reliable on Win10/11)
	if err := applyViaPowerShell(name, ipv4, prefix, gateway); err != nil {
		// 2) Fallback netsh
		if err2 := applyViaNetsh(name, ipv4, mask, gateway); err2 != nil {
			msg := fmt.Sprintf("配置失败: %v; netsh: %v", err, err2)
			if looksLikeAccessDenied(err) || looksLikeAccessDenied(err2) {
				msg += "。请以管理员身份运行 BMCTool 后重试"
			}
			return fmt.Errorf("%s", msg)
		}
	}

	// Verify the address actually landed on the adapter.
	deadline := time.Now().Add(3 * time.Second)
	var last error
	for time.Now().Before(deadline) {
		ok, verr := verifyInterfaceIPv4(name, ipv4)
		if verr == nil && ok {
			return nil
		}
		last = verr
		time.Sleep(200 * time.Millisecond)
	}
	if last != nil {
		return fmt.Errorf("已执行配置命令，但校验失败: %v", last)
	}
	return fmt.Errorf("已执行配置命令，但未在网卡 %s 上检测到 %s（请确认管理员权限 / 网卡名称）", name, ipv4)
}

func applyViaPowerShell(alias, ipv4 string, prefix int, gateway string) error {
	// Escape single quotes for PowerShell string literals.
	a := strings.ReplaceAll(alias, "'", "''")
	ip := strings.ReplaceAll(ipv4, "'", "''")
	gw := strings.ReplaceAll(gateway, "'", "''")

	script := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
$alias = '%s'
$ip = '%s'
$prefix = %d
$gw = '%s'
$adapter = Get-NetAdapter -Name $alias -ErrorAction Stop
# Remove existing IPv4 (keep link-local if any? remove all IPv4 for clean static set)
Get-NetIPAddress -InterfaceAlias $alias -AddressFamily IPv4 -ErrorAction SilentlyContinue |
  Where-Object { $_.IPAddress -notlike '169.254.*' } |
  Remove-NetIPAddress -Confirm:$false -ErrorAction SilentlyContinue
Get-NetRoute -InterfaceAlias $alias -AddressFamily IPv4 -ErrorAction SilentlyContinue |
  Where-Object { $_.DestinationPrefix -eq '0.0.0.0/0' } |
  Remove-NetRoute -Confirm:$false -ErrorAction SilentlyContinue
if ($gw -ne '') {
  New-NetIPAddress -InterfaceAlias $alias -IPAddress $ip -PrefixLength $prefix -DefaultGateway $gw -ErrorAction Stop | Out-Null
} else {
  New-NetIPAddress -InterfaceAlias $alias -IPAddress $ip -PrefixLength $prefix -ErrorAction Stop | Out-Null
}
Set-NetIPInterface -InterfaceAlias $alias -Dhcp Disabled -ErrorAction SilentlyContinue
'OK'
`, a, ip, prefix, gw)

	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return fmt.Errorf("%v: %s", err, text)
	}
	if !strings.Contains(text, "OK") {
		return fmt.Errorf("%s", text)
	}
	return nil
}

func applyViaNetsh(name, ipv4, mask, gateway string) error {
	args := []string{
		"interface", "ipv4", "set", "address",
		"name=" + name,
		"source=static",
		"address=" + ipv4,
		"mask=" + mask,
	}
	if gateway != "" {
		args = append(args, "gateway="+gateway, "gwmetric=1")
	}
	cmd := exec.Command("netsh", args...)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func verifyInterfaceIPv4(alias, wantIP string) (bool, error) {
	list, err := ListInterfaces()
	if err != nil {
		return false, err
	}
	for _, nic := range list {
		if !strings.EqualFold(nic.Name, alias) {
			continue
		}
		for _, a := range nic.Addresses {
			if a.IP == wantIP {
				return true, nil
			}
		}
		for _, ip := range nic.IPv4s {
			if ip == wantIP {
				return true, nil
			}
		}
		return false, fmt.Errorf("当前地址为 %v", nic.IPv4s)
	}
	return false, fmt.Errorf("未找到网卡 %s", alias)
}

func maskToPrefix(mask string) (int, error) {
	ip := net.ParseIP(mask).To4()
	if ip == nil {
		return 0, fmt.Errorf("子网掩码无效")
	}
	ones, bits := net.IPMask(ip).Size()
	if bits != 32 {
		return 0, fmt.Errorf("子网掩码无效")
	}
	return ones, nil
}

func looksLikeAccessDenied(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "access is denied") ||
		strings.Contains(s, "拒绝访问") ||
		strings.Contains(s, "elevat") ||
		strings.Contains(s, "administrator") ||
		strings.Contains(s, "权限")
}
