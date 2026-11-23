// Package rules decides whether a DNS query should use the custom DNS.
package rules

import (
	"strings"
)

type Rule struct {
	Type    string `json:"type"`  // "app" or "domain"
	Value   string `json:"value"` // process name (cursor, Cursor.exe) or domain suffix (chatgpt.com)
	Enabled bool   `json:"enabled"`
}

// Match reports whether the query (from processName, for qname) hits a rule.
// Priority: app rules first, then domain rules; first enabled match wins.
func Match(rs []Rule, processName, qname string) bool {
	proc := normalizeProc(processName)
	q := strings.ToLower(strings.TrimSuffix(qname, "."))

	for _, r := range rs {
		if !r.Enabled {
			continue
		}
		if r.Type == "app" && proc != "" && proc == normalizeProc(r.Value) {
			return true
		}
	}
	for _, r := range rs {
		if !r.Enabled {
			continue
		}
		if r.Type == "domain" && domainMatches(r.Value, q) {
			return true
		}
	}
	return false
}

// normalizeProc lowercases, strips ".exe" and the path so "Cursor.exe" == "cursor".
func normalizeProc(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if i := strings.LastIndexAny(v, `/\`); i >= 0 {
		v = v[i+1:]
	}
	return strings.TrimSuffix(v, ".exe")
}

// domainMatches: rule "chatgpt.com" matches "chatgpt.com" and "www.chatgpt.com",
// but NOT "notchatgpt.com".
func domainMatches(rule, q string) bool {
	rule = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(rule), "."))
	if rule == "" || q == "" {
		return false
	}
	if q == rule {
		return true
	}
	return strings.HasSuffix(q, "."+rule)
}
