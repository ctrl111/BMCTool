package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultListenIsLoopback(t *testing.T) {
	cfg := Default()
	if cfg.Listen != "127.0.0.1:8080" {
		t.Fatalf("listen = %q, want 127.0.0.1:8080", cfg.Listen)
	}
	if cfg.CredentialStore != CredentialStoreMemory {
		t.Fatalf("credential_store = %q", cfg.CredentialStore)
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

func TestValidateRejectsBadListen(t *testing.T) {
	cfg := Default()
	cfg.Listen = "not-an-addr"
	if err := Validate(cfg); err == nil {
		t.Fatal("expected error")
	}
}

func TestSaveAndLoadJSON(t *testing.T) {
	dir := t.TempDir()
	prev, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prev) })

	cfg := Default()
	cfg.Listen = "127.0.0.1:9090"
	cfg.DataDir = "mydata"
	cfg.DefaultInsecureTLS = true
	cfg.CredentialStore = CredentialStoreOS
	cfg.RememberCredentials = true
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join("configs", "default.json")); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Listen != cfg.Listen || got.DataDir != cfg.DataDir {
		t.Fatalf("got %+v", got)
	}
	if !got.DefaultInsecureTLS || !got.RememberCredentials || got.CredentialStore != CredentialStoreOS {
		t.Fatalf("prefs = %+v", got)
	}
}
