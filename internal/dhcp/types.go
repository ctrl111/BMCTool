package dhcp

import "time"

// Config is the DHCP service configuration shown on the UI.
type Config struct {
	InterfaceName string `json:"interfaceName"`
	IPv4          string `json:"ipv4"`
	SubnetMask    string `json:"subnetMask"`
	Gateway       string `json:"gateway"`
	AutoStart     bool   `json:"autoStart"`

	PoolStart  string `json:"poolStart"`
	PoolEnd    string `json:"poolEnd"`
	LeaseHours int    `json:"leaseHours"`
	DNS        string `json:"dns"`

	IPv4Only       bool `json:"ipv4Only"`
	EnableReserve  bool `json:"enableReserve"`
	SystemLog      bool `json:"systemLog"`
}

// IPv4Address is an address assigned on a NIC.
type IPv4Address struct {
	IP   string `json:"ip"`
	Mask string `json:"mask"`
	CIDR string `json:"cidr"`
}

// InterfaceInfo describes a local NIC.
type InterfaceInfo struct {
	Name        string        `json:"name"`
	DisplayName string        `json:"displayName"`
	Index       int           `json:"index"`
	MAC         string        `json:"mac"`
	IPv4s       []string      `json:"ipv4s"`
	Addresses   []IPv4Address `json:"addresses"`
	Up          bool          `json:"up"`
}

// Lease is an assigned address.
type Lease struct {
	IP       string    `json:"ip"`
	MAC      string    `json:"mac"`
	Hostname string    `json:"hostname"`
	Vendor   string    `json:"vendor"`
	Status   string    `json:"status"`
	ExpireAt time.Time `json:"expireAt"`
}

// Reservation is a static MAC → IP binding (address reservation).
type Reservation struct {
	MAC  string `json:"mac"`
	IP   string `json:"ip"`
	Note string `json:"note,omitempty"`
}

// LogEntry is a service log line.
type LogEntry struct {
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}

// Status is the runtime snapshot for the UI.
type Status struct {
	Running       bool          `json:"running"`
	Config        Config        `json:"config"`
	Leases        []Lease       `json:"leases"`
	Reservations  []Reservation `json:"reservations"`
	Logs          []LogEntry    `json:"logs"`
	Error         string        `json:"error,omitempty"`
}

// PingResult is connectivity test output.
type PingResult struct {
	Target   string `json:"target"`
	Source   string `json:"source"`
	OK       bool   `json:"ok"`
	Summary  string `json:"summary"`
	Sent     int    `json:"sent"`
	Received int    `json:"received"`
	LossPct  int    `json:"lossPct"`
	AvgMs    int    `json:"avgMs"`
	Raw      string `json:"raw"`
}

func DefaultConfig() Config {
	return Config{
		InterfaceName: "",
		IPv4:          "192.168.100.1",
		SubnetMask:    "255.255.255.0",
		Gateway:       "",
		AutoStart:     true,
		PoolStart:     "192.168.100.100",
		PoolEnd:       "192.168.100.199",
		LeaseHours:    24,
		DNS:           "",
		IPv4Only:      true,
		EnableReserve: false,
		SystemLog:     false,
	}
}
