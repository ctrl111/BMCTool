package config

import "testing"

func TestDefaultListenIsLoopback(t *testing.T) {
	cfg := Default()
	if cfg.Listen != "127.0.0.1:8080" {
		t.Fatalf("listen = %q, want 127.0.0.1:8080", cfg.Listen)
	}
}

func TestParseSimpleYAML(t *testing.T) {
	m, err := parseSimpleYAML("listen: \"127.0.0.1:9090\"\ndata_dir: data\n")
	if err != nil {
		t.Fatal(err)
	}
	if m["listen"] != "127.0.0.1:9090" {
		t.Fatalf("listen = %q", m["listen"])
	}
	if m["data_dir"] != "data" {
		t.Fatalf("data_dir = %q", m["data_dir"])
	}
}
