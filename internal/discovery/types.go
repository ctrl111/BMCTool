package discovery

import "time"

// Hit is one discovered BMC address clue.
type Hit struct {
	IP        string    `json:"ip"`
	MAC       string    `json:"mac,omitempty"`
	Mask      string    `json:"mask,omitempty"`
	CIDR      string    `json:"cidr,omitempty"` // inferred network, e.g. 192.168.0.0/24
	Source    string    `json:"source"`         // dhcp | ssdp | arp
	Hostname  string    `json:"hostname,omitempty"`
	Note      string    `json:"note,omitempty"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
}

// LogEntry is a service log line.
type LogEntry struct {
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}

// Status is the runtime snapshot for the UI.
type Status struct {
	Listening     bool       `json:"listening"`
	InterfaceName string     `json:"interfaceName"`
	InterfaceIdx  int        `json:"interfaceIndex"`
	DHCPListening bool       `json:"dhcpListening"`
	Hits          []Hit      `json:"hits"`
	Logs          []LogEntry `json:"logs"`
	Warning       string     `json:"warning,omitempty"`
	Error         string     `json:"error,omitempty"`
}
