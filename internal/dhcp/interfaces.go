package dhcp

import (
	"fmt"
	"net"
	"strings"
)

// ListInterfaces returns usable IPv4 network interfaces via Go stdlib.
// No PowerShell — avoids console flash and encoding issues on Windows.
func ListInterfaces() ([]InterfaceInfo, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	out := make([]InterfaceInfo, 0, len(ifaces))
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		// Skip adapters that are permanently gone / have no hardware addr and no IPs.
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		ipv4s := make([]string, 0)
		addresses := make([]IPv4Address, 0)
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP == nil || ipnet.IP.To4() == nil {
				continue
			}
			ip4 := ipnet.IP.To4()
			mask := net.IP(ipnet.Mask).To4()
			maskStr := "255.255.255.0"
			if mask != nil {
				maskStr = mask.String()
			}
			ones, bits := ipnet.Mask.Size()
			cidr := ip4.String()
			if bits == 32 {
				cidr = fmt.Sprintf("%s/%d", ip4.String(), ones)
			}
			ipv4s = append(ipv4s, ip4.String())
			addresses = append(addresses, IPv4Address{
				IP:   ip4.String(),
				Mask: maskStr,
				CIDR: cidr,
			})
		}
		name := strings.TrimSpace(iface.Name)
		if name == "" {
			continue
		}
		out = append(out, InterfaceInfo{
			Name:        name,
			DisplayName: name,
			Index:       iface.Index,
			MAC:         strings.ToUpper(iface.HardwareAddr.String()),
			IPv4s:       ipv4s,
			Addresses:   addresses,
			Up:          iface.Flags&net.FlagUp != 0,
		})
	}
	if len(out) == 0 {
		return out, fmt.Errorf("未发现可用网卡")
	}
	return out, nil
}
