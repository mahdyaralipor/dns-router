// Package rules decides whether a DNS query should use the custom DNS.
package rules

import (
	"strings"
)

type Rule struct {
	Type  string `json:"type"`  // "app" or "domain"
	Value string `json:"value"` // process name (cursor, Cursor.exe) or domain suffix (chatgpt.com)
	// Mode is the list this rule belongs to: whitelist or blacklist. The two
	// lists are independent, so switching modes never repurposes an entry.
	// Empty means a legacy rule and applies to every mode.
	Mode    string `json:"mode,omitempty"`
	Enabled bool   `json:"enabled"`
}

// Match reports whether the query (from processName, for qname) hits an enabled
// rule belonging to mode. Priority: app rules first, then domain rules; first
// enabled match wins. Rules without a mode (legacy configs) match every mode.
func Match(rs []Rule, mode, processName, qname string) bool {
	proc := normalizeProc(processName)
	q := strings.ToLower(strings.TrimSuffix(qname, "."))

	for _, r := range rs {
		if !r.Enabled || (r.Mode != "" && r.Mode != mode) {
			continue
		}
		if r.Type == "app" && proc != "" && proc == normalizeProc(r.Value) {
			return true
		}
	}
	for _, r := range rs {
		if !r.Enabled || (r.Mode != "" && r.Mode != mode) {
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

// CleanDomain normalizes a domain rule: strips scheme, path/query/fragment,
// a leading "*." and the trailing dot, and lowercases it. "https://Ex.com/a/"
// becomes "ex.com".
func CleanDomain(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if i := strings.Index(v, "://"); i >= 0 {
		v = v[i+3:]
	}
	if i := strings.IndexAny(v, "/?#"); i >= 0 {
		v = v[:i]
	}
	v = strings.TrimPrefix(v, "*.")
	return strings.TrimSuffix(v, ".")
}

// ValidDomain reports whether v is a plain hostname with at least two labels.
func ValidDomain(v string) bool {
	if v == "" || len(v) > 253 || !strings.Contains(v, ".") {
		return false
	}
	for _, label := range strings.Split(v, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		for i, c := range label {
			ok := c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-'
			if !ok || (c == '-' && (i == 0 || i == len(label)-1)) {
				return false
			}
		}
	}
	return true
}

// CleanApp normalizes a process rule ("/usr/bin/Cursor.exe" -> "cursor").
func CleanApp(v string) string { return normalizeProc(v) }

// domainMatches: rule "chatgpt.com" matches "chatgpt.com" and "www.chatgpt.com",
// but NOT "notchatgpt.com". Rule values are normalized first, so old rules
// saved as "https://chatgpt.com/" keep working.
func domainMatches(rule, q string) bool {
	rule = CleanDomain(rule)
	if rule == "" || q == "" {
		return false
	}
	if q == rule {
		return true
	}
	return strings.HasSuffix(q, "."+rule)
}
