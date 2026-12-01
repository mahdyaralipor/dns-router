package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadDefaultsModeToWhitelist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"custom_dns":"1.1.1.1","rules":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != ModeWhitelist {
		t.Errorf("legacy config mode = %q, want %q", c.Mode, ModeWhitelist)
	}

	// Rules saved before the lists were split join the mode in effect.
	if err := os.WriteFile(path, []byte(`{"custom_dns":"1.1.1.1","rules":[{"type":"domain","value":"a.example","enabled":true}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Rules) != 1 || c.Rules[0].Mode != ModeWhitelist {
		t.Errorf("legacy rule mode = %+v, want whitelist", c.Rules)
	}

	if err := os.WriteFile(path, []byte(`{"mode":"blacklist","rules":[{"type":"domain","value":"b.example","enabled":true}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != ModeBlacklist {
		t.Errorf("mode = %q, want %q", c.Mode, ModeBlacklist)
	}
	if len(c.Rules) != 1 || c.Rules[0].Mode != ModeBlacklist {
		t.Errorf("blacklist rule mode = %+v, want blacklist", c.Rules)
	}
}

func TestSplitUpstreams(t *testing.T) {
	got := SplitUpstreams(" 1.1.1.1, 8.8.8.8  9.9.9.9;https://dns.example/dns-query ")
	want := []string{"1.1.1.1", "8.8.8.8", "9.9.9.9", "https://dns.example/dns-query"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SplitUpstreams = %q, want %q", got, want)
	}
	if got := SplitUpstreams(" , "); len(got) != 0 {
		t.Errorf("SplitUpstreams(blank) = %q, want empty", got)
	}
}
