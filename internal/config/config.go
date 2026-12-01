// Package config loads/saves the dnsrouter JSON config.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"dnsrouter/internal/rules"
)

type Config struct {
	// CustomDNS is the single user-provided upstream: "1.2.3.4" (UDP) or "https://..." (DoH).
	CustomDNS string `json:"custom_dns"`
	// UsageURL is the base URL of the DNS service's panel (it must expose the
	// bandwidth report the UI reads). Empty disables the usage panel.
	UsageURL string `json:"usage_url,omitempty"`
	// Paused powers the split DNS off: it restores the system resolver and sends
	// any query that still reaches the proxy to DefaultUpstreams.
	Paused bool `json:"paused"`
	// Mode says what Rules mean: ModeWhitelist (listed → custom DNS) or
	// ModeBlacklist (listed → system DNS). Empty reads as whitelist.
	Mode string `json:"mode"`
	// DefaultUpstreams are the system's original DNS servers (captured at install);
	// everything not routed to CustomDNS goes here.
	DefaultUpstreams []string     `json:"default_upstreams"`
	Rules            []rules.Rule `json:"rules"`
}

const (
	ModeWhitelist = "whitelist"
	ModeBlacklist = "blacklist"
)

// ValidMode reports whether m is a mode the proxy understands.
func ValidMode(m string) bool { return m == ModeWhitelist || m == ModeBlacklist }

// SplitUpstreams parses CustomDNS: one or more servers separated by commas,
// semicolons or spaces ("1.1.1.1, 8.8.8.8"). Later ones are fallbacks.
func SplitUpstreams(s string) []string {
	s = strings.ReplaceAll(s, ",", " ")
	s = strings.ReplaceAll(s, ";", " ")
	return strings.Fields(s)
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
	if c.Mode == "" {
		c.Mode = ModeWhitelist
	}
	// Older configs may hold pasted URLs ("https://site.com/"); normalize on
	// read so they match (rules.Match cleans too) and the UI shows a host.
	// Rules saved before lists were separated belong to the mode in effect.
	for i := range c.Rules {
		if c.Rules[i].Mode == "" {
			c.Rules[i].Mode = c.Mode
		}
		if c.Rules[i].Type == "domain" {
			c.Rules[i].Value = rules.CleanDomain(c.Rules[i].Value)
		} else {
			c.Rules[i].Value = rules.CleanApp(c.Rules[i].Value)
		}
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
