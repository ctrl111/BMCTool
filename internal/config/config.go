package config

import (
	"encoding/json"
	"os"
	"strings"
)

// Config holds process-wide settings.
type Config struct {
	Listen  string `json:"listen" yaml:"listen"`
	DataDir string `json:"data_dir" yaml:"data_dir"`
}

// Default returns safe offline defaults (loopback only).
func Default() Config {
	return Config{
		Listen:  "127.0.0.1:8080",
		DataDir: "data",
	}
}

// Load reads configs/default.yaml (minimal key: value parser) or
// configs/default.json when present; otherwise returns Default.
func Load() (Config, error) {
	cfg := Default()

	if data, err := os.ReadFile("configs/default.json"); err == nil {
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
	return normalize(cfg), nil
}

func normalize(cfg Config) Config {
	if cfg.Listen == "" {
		cfg.Listen = Default().Listen
	}
	if cfg.DataDir == "" {
		cfg.DataDir = Default().DataDir
	}
	return cfg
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
