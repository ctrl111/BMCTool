package dhcp

import (
	"fmt"
	"net"
	"strings"
)

// resolveInterface finds the NIC selected in DHCP config (by name, then by IPv4).
func resolveInterface(cfg Config) (*net.Interface, error) {
	name := strings.TrimSpace(cfg.InterfaceName)
	wantIP := net.ParseIP(strings.TrimSpace(cfg.IPv4)).To4()

	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}

	if name != "" {
		for i := range ifaces {
			iface := &ifaces[i]
			if iface.Name == name || strings.EqualFold(iface.Name, name) {
				return iface, nil
			}
		}
	}

	if wantIP != nil {
		for i := range ifaces {
			iface := &ifaces[i]
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				ipnet, ok := a.(*net.IPNet)
				if !ok || ipnet.IP == nil || ipnet.IP.To4() == nil {
					continue
				}
				if ipnet.IP.To4().Equal(wantIP) {
					return iface, nil
				}
			}
		}
	}

	if name != "" {
		return nil, fmt.Errorf("找不到网卡 %q（请重新选择以太网网卡）", name)
	}
	return nil, fmt.Errorf("未指定网卡，且无法根据本机 IP %s 匹配接口", cfg.IPv4)
}
