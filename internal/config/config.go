package config

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

const (
	// CredentialStoreMemory keeps passwords only in process memory.
	CredentialStoreMemory = "memory"
	// CredentialStoreOS prefers OS keyring/DPAPI when available (falls back to memory until implemented).
	CredentialStoreOS = "os"
)

// Config holds process-wide settings.
type Config struct {
	Listen              string `json:"listen" yaml:"listen"`
	DataDir             string `json:"data_dir" yaml:"data_dir"`
	DefaultInsecureTLS  bool   `json:"default_insecure_tls" yaml:"default_insecure_tls"`
	CredentialStore     string `json:"credential_store" yaml:"credential_store"`
	RememberCredentials bool   `json:"remember_credentials" yaml:"remember_credentials"`
}

// Default returns safe offline defaults (loopback only).
func Default() Config {
	return Config{
		Listen:              "127.0.0.1:8080",
		DataDir:             "data",
		DefaultInsecureTLS:  false,
		CredentialStore:     CredentialStoreMemory,
		RememberCredentials: false,
	}
}

// ConfigFilePath returns the preferred writable config path (JSON).
func ConfigFilePath() string {
	return filepath.Join("configs", "default.json")
}

// Load reads configs/default.yaml (minimal key: value parser) or
// configs/default.json when present; otherwise returns Default.
func Load() (Config, error) {
	cfg := Default()

	if data, err := os.ReadFile(ConfigFilePath()); err == nil {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return cfg, err
		}
		return normalize(cfg), nil
	} else if !os.IsNotExist(err) {
		return cfg, err
	}

	data, err := os.ReadFile("configs/default.yaml")
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	parsed, err := parseSimpleYAML(string(data))
	if err != nil {
		return cfg, err
	}
	if v, ok := parsed["listen"]; ok {
		cfg.Listen = v
	}
	if v, ok := parsed["data_dir"]; ok {
		cfg.DataDir = v
	}
	if v, ok := parsed["credential_store"]; ok {
		cfg.CredentialStore = v
	}
	if v, ok := parsed["default_insecure_tls"]; ok {
		cfg.DefaultInsecureTLS = parseBool(v)
	}
	if v, ok := parsed["remember_credentials"]; ok {
		cfg.RememberCredentials = parseBool(v)
	}
	return normalize(cfg), nil
}

// Save writes cfg as JSON to configs/default.json (creates configs/ if needed).
func Save(cfg Config) error {
	cfg = normalize(cfg)
	if err := Validate(cfg); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(ConfigFilePath()), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := ConfigFilePath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, ConfigFilePath())
}

// Validate checks listen address and data directory basics.
func Validate(cfg Config) error {
	cfg = normalize(cfg)
	host, port, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		return fmt.Errorf("监听地址无效，需为 host:port，例如 127.0.0.1:8080")
	}
	if host == "" || port == "" {
		return fmt.Errorf("监听地址无效，需为 host:port，例如 127.0.0.1:8080")
	}
	if strings.TrimSpace(cfg.DataDir) == "" {
		return fmt.Errorf("数据目录不能为空")
	}
	switch cfg.CredentialStore {
	case CredentialStoreMemory, CredentialStoreOS:
	default:
		return fmt.Errorf("凭据存储方式无效：%s", cfg.CredentialStore)
	}
	return nil
}

func normalize(cfg Config) Config {
	def := Default()
	if cfg.Listen == "" {
		cfg.Listen = def.Listen
	}
	if cfg.DataDir == "" {
		cfg.DataDir = def.DataDir
	}
	cfg.CredentialStore = strings.ToLower(strings.TrimSpace(cfg.CredentialStore))
	if cfg.CredentialStore == "" {
		cfg.CredentialStore = def.CredentialStore
	}
	return cfg
}

func parseBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// parseSimpleYAML handles flat `key: value` YAML used by default.yaml.
// Full YAML (gopkg.in/yaml.v3) will be introduced when feature configs grow.
func parseSimpleYAML(text string) (map[string]string, error) {
	out := make(map[string]string)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			return nil, errInvalidYAML(line)
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		val = strings.Trim(val, `"'`)
		out[key] = val
	}
	return out, nil
}

type yamlError string

func (e yamlError) Error() string { return string(e) }

func errInvalidYAML(line string) error {
	return yamlError("invalid yaml line: " + line)
}
