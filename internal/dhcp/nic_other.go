//go:build !windows

package dhcp

import "fmt"

// ApplyInterfaceIPv4 is not implemented on non-Windows yet.
func ApplyInterfaceIPv4(name, ipv4, mask, gateway string) error {
	return fmt.Errorf("当前平台暂不支持自动配置网卡 IP，请手动将 %s 设为 %s/%s", name, ipv4, mask)
}
