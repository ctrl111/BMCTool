package discovery

import "testing"

func TestInferCIDR(t *testing.T) {
	got := inferCIDR("192.168.0.120", "255.255.255.0")
	if got != "192.168.0.0/24" {
		t.Fatalf("got %s", got)
	}
	got = inferCIDR("10.1.2.3", "")
	if got != "10.1.2.0/24" {
		t.Fatalf("default /24 got %s", got)
	}
}

func TestNormalizeMAC(t *testing.T) {
	if normalizeMAC("00-0c-29-a6-fe-d1") != "00:0C:29:A6:FE:D1" {
		t.Fatal(normalizeMAC("00-0c-29-a6-fe-d1"))
	}
	if normalizeMAC("00:00:00:00:00:00") != "" {
		t.Fatal("zero mac should be empty")
	}
}

func TestIsIgnoredIP(t *testing.T) {
	if !isIgnoredIP("127.0.0.1") || !isIgnoredIP("169.254.1.1") || !isIgnoredIP("224.0.0.1") {
		t.Fatal("expected ignored")
	}
	if isIgnoredIP("192.168.1.10") {
		t.Fatal("should not ignore private IP")
	}
}
