package rules

import "testing"

func TestMatch(t *testing.T) {
	rs := []Rule{
		{Type: "app", Value: "Cursor.exe", Enabled: true},
		{Type: "domain", Value: "chatgpt.com", Enabled: true},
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
	}
	for _, c := range cases {
		if got := Match(rs, c.proc, c.qname); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.proc, c.qname, got, c.want)
		}
	}
}

func TestAppBeatsDomainOrderIrrelevant(t *testing.T) {
	// Both rule types hit different things; each must match independently.
	rs := []Rule{
		{Type: "domain", Value: "cursor.com", Enabled: true},
		{Type: "app", Value: "chatgpt", Enabled: true},
	}
	if !Match(rs, "chatgpt", "google.com") {
		t.Error("app rule should match even when domain rule exists")
	}
	if !Match(rs, "firefox", "www.cursor.com") {
		t.Error("domain rule should match even when app rule exists")
	}
}
