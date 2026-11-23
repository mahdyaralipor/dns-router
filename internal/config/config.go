// Package config loads/saves the dnsrouter JSON config.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"

	"dnsrouter/internal/rules"
)

type Config struct {
	// CustomDNS is the single user-provided upstream: "1.2.3.4" (UDP) or "https://..." (DoH).
	CustomDNS string `json:"custom_dns"`
	// DefaultUpstreams are the system's original DNS servers (captured at install);
	// everything not matching a rule goes here.
	DefaultUpstreams []string     `json:"default_upstreams"`
	Rules            []rules.Rule `json:"rules"`
}

// DefaultPath is where the daemon and the web UI both read/write.
func DefaultPath() string {
	if p := os.Getenv("DNSROUTER_CONFIG"); p != "" {
		return p
	}
	return "/etc/dnsrouter/config.json"
}

func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func (c *Config) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}
