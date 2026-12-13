package discovery

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/bmctool/bmctool/internal/dhcp"
)

const ssdpMulticast = "239.255.255.250:1900"

func (s *Service) runSSDP(ctx context.Context, nic *dhcp.InterfaceInfo) {
	ifi, err := net.InterfaceByIndex(nic.Index)
	if err != nil {
		ifi, err = net.InterfaceByName(nic.Name)
	}
	if err != nil {
		s.log("warn", fmt.Sprintf("SSDP：无法打开网卡 %s: %v", nic.Name, err))
		return
	}

	group := &net.UDPAddr{IP: net.ParseIP("239.255.255.250"), Port: 1900}
	conn, err := net.ListenMulticastUDP("udp4", ifi, group)
	if err != nil {
		// Fallback: unbound UDP that can still send M-SEARCH and receive unicast replies.
		conn, err = net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
		if err != nil {
			s.log("warn", fmt.Sprintf("SSDP 监听失败: %v", err))
			return
		}
		s.log("warn", "SSDP 组播加入失败，已降级为普通 UDP（仍可发 M-SEARCH）")
	} else {
		s.log("info", fmt.Sprintf("SSDP 监听已开启 · %s @ %s", ssdpMulticast, nic.Name))
	}
	defer conn.Close()

	_ = conn.SetReadBuffer(65535)

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	// Initial + periodic M-SEARCH.
	s.sendSSDPSearches(conn, group)
	ticker := time.NewTicker(8 * time.Second)
	defer ticker.Stop()

	buf := make([]byte, 8192)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.sendSSDPSearches(conn, group)
		default:
		}

		_ = conn.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
		n, src, err := conn.ReadFromUDP(buf)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			continue
		}
		s.handleSSDPPacket(buf[:n], src)
	}
}

func (s *Service) sendSSDPSearches(conn *net.UDPConn, group *net.UDPAddr) {
	sts := []string{
		"urn:dmtf-org:service:redfish-rest:1",
		"urn:dmtf-org:service:redfish-rest:1:0",
		"ssdp:all",
	}
	for _, st := range sts {
		msg := fmt.Sprintf(
			"M-SEARCH * HTTP/1.1\r\n"+
				"HOST: 239.255.255.250:1900\r\n"+
				"MAN: \"ssdp:discover\"\r\n"+
				"MX: 2\r\n"+
				"ST: %s\r\n\r\n", st)
		_, _ = conn.WriteToUDP([]byte(msg), group)
	}
}

func (s *Service) handleSSDPPacket(raw []byte, src *net.UDPAddr) {
	text := string(raw)
	if !strings.Contains(text, "HTTP/") && !strings.HasPrefix(text, "NOTIFY") {
		return
	}
	upper := strings.ToUpper(text)
	if !strings.Contains(upper, "REDFISH") &&
		!strings.Contains(upper, "LOCATION:") &&
		!strings.HasPrefix(strings.TrimSpace(upper), "NOTIFY") {
		// Still accept NOTIFY/200 OK with LOCATION from management devices.
		if !strings.Contains(upper, "LOCATION:") {
			return
		}
	}

	ip := ""
	if src != nil && src.IP != nil && src.IP.To4() != nil {
		ip = src.IP.To4().String()
	}
	location := headerValue(text, "LOCATION")
	if locIP := hostFromURL(location); locIP != "" {
		ip = locIP
	}
	if ip == "" {
		return
	}
	st := headerValue(text, "ST")
	if st == "" {
		st = headerValue(text, "NT")
	}
	note := "SSDP"
	if location != "" {
		note = "SSDP " + location
	} else if st != "" {
		note = "SSDP " + st
	}
	s.addHit(Hit{
		IP:     ip,
		Source: "ssdp",
		Note:   note,
	})
}

func headerValue(msg, key string) string {
	sc := bufio.NewScanner(strings.NewReader(msg))
	key = strings.ToUpper(key) + ":"
	for sc.Scan() {
		line := sc.Text()
		if len(line) == 0 {
			continue
		}
		upper := strings.ToUpper(line)
		if strings.HasPrefix(upper, key) {
			return strings.TrimSpace(line[len(key):])
		}
	}
	return ""
}

func hostFromURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil && ip.To4() != nil {
		return ip.To4().String()
	}
	return ""
}
