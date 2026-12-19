package ipmi

import (
	"testing"

	"github.com/bougou/go-ipmi/pkg/command/chassis"
)

func TestParseHostPort(t *testing.T) {
	tests := []struct {
		host    string
		port    int
		wantH   string
		wantP   int
		wantErr bool
	}{
		{"192.168.1.100", 0, "192.168.1.100", 623, false},
		{"192.168.1.100", 1623, "192.168.1.100", 1623, false},
		{"192.168.1.100:623", 0, "192.168.1.100", 623, false},
		{"https://192.168.1.100", 0, "192.168.1.100", 623, false},
		{"https://192.168.1.100:8443/redfish/v1", 0, "192.168.1.100", 8443, false},
		{"", 0, "", 0, true},
		{"bmc.local:99999", 0, "", 0, true},
	}
	for _, tc := range tests {
		h, p, err := parseHostPort(tc.host, tc.port)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("parseHostPort(%q,%d) expected error", tc.host, tc.port)
			}
			continue
		}
		if err != nil {
			t.Fatalf("parseHostPort(%q,%d): %v", tc.host, tc.port, err)
		}
		if h != tc.wantH || p != tc.wantP {
			t.Fatalf("parseHostPort(%q,%d) = %q,%d want %q,%d", tc.host, tc.port, h, p, tc.wantH, tc.wantP)
		}
	}
}

func TestMapPowerAction(t *testing.T) {
	cases := map[PowerAction]chassis.ChassisControl{
		PowerOn:    chassis.ChassisControlPowerUp,
		PowerOff:   chassis.ChassisControlPowerDown,
		PowerCycle: chassis.ChassisControlPowerCycle,
		PowerReset: chassis.ChassisControlHardReset,
		PowerSoft:  chassis.ChassisControlSoftShutdown,
		PowerDiag:  chassis.ChassisControlDiagnosticInterrupt,
		"ON":       chassis.ChassisControlPowerUp,
	}
	for in, want := range cases {
		got, err := mapPowerAction(in)
		if err != nil {
			t.Fatalf("mapPowerAction(%q): %v", in, err)
		}
		if got != want {
			t.Fatalf("mapPowerAction(%q) = %v want %v", in, got, want)
		}
	}
	if _, err := mapPowerAction("boom"); err == nil {
		t.Fatal("expected error for unknown action")
	}
}
