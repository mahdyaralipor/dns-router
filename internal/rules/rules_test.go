package rules

import "testing"

func TestMatch(t *testing.T) {
	rs := []Rule{
		{Type: "app", Value: "Cursor.exe", Enabled: true},
		{Type: "domain", Value: "chatgpt.com", Enabled: true},
		{Type: "domain", Value: "https://Legacy.example/path", Enabled: true},
		{Type: "app", Value: "disabled-app", Enabled: false},
	}
	cases := []struct {
		proc, qname string
		want        bool
	}{
		{"cursor", "api.openai.com", true},       // app rule, lowercase
		{"Cursor.exe", "example.com", true},      // .exe + case
		{"/usr/bin/cursor", "example.com", true}, // full path
		{"", "api.chatgpt.com", true},            // domain rule, no proc info
		{"chrome", "www.chatgpt.com", true},      // subdomain of rule
		{"chrome", "chatgpt.com", true},          // exact
		{"chrome", "notchatgpt.com", false},      // no suffix-boundary match
		{"chrome", "example.com", false},         // no rule hits
		{"disabled-app", "x.com", false},         // disabled rule ignored
		{"chrome", "chatgpt.com.", true},         // trailing dot FQDN
		{"chrome", "www.legacy.example", true},   // old rule saved as a URL still matches
	}
	for _, c := range cases {
		if got := Match(rs, "whitelist", c.proc, c.qname); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.proc, c.qname, got, c.want)
		}
	}
}

func TestMatchModeSeparation(t *testing.T) {
	rs := []Rule{
		{Type: "domain", Value: "white.example", Mode: "whitelist", Enabled: true},
		{Type: "domain", Value: "black.example", Mode: "blacklist", Enabled: true},
		{Type: "domain", Value: "legacy.example", Enabled: true}, // no mode
	}
	cases := []struct {
		mode, qname string
		want        bool
	}{
		{"whitelist", "white.example", true},
		{"whitelist", "black.example", false}, // the blacklist entry must not leak
		{"blacklist", "black.example", true},
		{"blacklist", "white.example", false},
		{"whitelist", "legacy.example", true}, // old entries still apply
		{"blacklist", "legacy.example", true},
	}
	for _, c := range cases {
		if got := Match(rs, c.mode, "", c.qname); got != c.want {
			t.Errorf("Match(%s, %q) = %v, want %v", c.mode, c.qname, got, c.want)
		}
	}
}

func TestCleanDomain(t *testing.T) {
	cases := map[string]string{
		"https://ChatGPT.com/":       "chatgpt.com",
		"http://www.x.com/a/b?c=1#d": "www.x.com",
		"*.notion.so.":               "notion.so",
		"  Example.COM  ":            "example.com",
		"chatgpt.com":                "chatgpt.com",
	}
	for in, want := range cases {
		if got := CleanDomain(in); got != want {
			t.Errorf("CleanDomain(%q) = %q, want %q", in, got, want)
		}
	}

	for _, ok := range []string{"example.com", "a-b.co", "www.example.co.uk"} {
		if !ValidDomain(ok) {
			t.Errorf("ValidDomain(%q) = false, want true", ok)
		}
	}
	for _, bad := range []string{"", "example", "-x.com", "x-.com", "x..com", "x y.com", "x_y.com"} {
		if ValidDomain(bad) {
			t.Errorf("ValidDomain(%q) = true, want false", bad)
		}
	}
}

func TestAppBeatsDomainOrderIrrelevant(t *testing.T) {
	// Both rule types hit different things; each must match independently.
	rs := []Rule{
		{Type: "domain", Value: "cursor.com", Enabled: true},
		{Type: "app", Value: "chatgpt", Enabled: true},
	}
	if !Match(rs, "whitelist", "chatgpt", "google.com") {
		t.Error("app rule should match even when domain rule exists")
	}
	if !Match(rs, "whitelist", "firefox", "www.cursor.com") {
		t.Error("domain rule should match even when app rule exists")
	}
}
