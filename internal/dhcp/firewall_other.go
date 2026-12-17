//go:build !windows

package dhcp

func ensureDHCPFirewall() error { return nil }
