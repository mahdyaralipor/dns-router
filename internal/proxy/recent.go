package proxy

import (
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// recentWindow is how long a query keeps meaning "this app uses that
	// domain". A route change inside the window resets the app that asked.
	recentWindow = 10 * time.Minute
	// recentMaxNames bounds the log: DNS names can be random, and this map
	// must not grow forever.
	recentMaxNames = 2048
)

// recentLog remembers which process asked for which name, so turning a domain
// route off can reset the app that still reuses its cached answer.
type recentLog struct {
	mu   sync.Mutex
	seen map[string]map[string]time.Time // qname -> app -> last query
}

// resolverProcs answer DNS on behalf of other apps. Resetting them would drop
// unrelated connections (svchost hosts many Windows services) and still not
// reach the app that cached the answer, so they are never tracked as clients.
var resolverProcs = map[string]bool{
	"svchost":          true,
	"systemd-resolve":  true,
	"systemd-resolved": true,
	"nscd":             true,
	"dnsmasq":          true,
	"dnscache":         true,
	"unbound":          true,
}

func (l *recentLog) add(qname, proc string) {
	q := cleanQName(qname)
	proc = strings.ToLower(strings.TrimSpace(proc))
	if q == "" || proc == "" || resolverProcs[proc] {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.seen == nil {
		l.seen = map[string]map[string]time.Time{}
	}
	procs := l.seen[q]
	if procs == nil {
		procs = map[string]time.Time{}
		l.seen[q] = procs
	}
	now := time.Now()
	procs[proc] = now
	if len(l.seen) > recentMaxNames {
		l.pruneLocked(now)
	}
}

// pruneLocked drops stale names, and starts over when the window is full of
// fresh ones. The log is a best-effort hint, never a source of truth.
func (l *recentLog) pruneLocked(now time.Time) {
	cutoff := now.Add(-recentWindow)
	for q, procs := range l.seen {
		for proc, at := range procs {
			if at.Before(cutoff) {
				delete(procs, proc)
			}
		}
		if len(procs) == 0 {
			delete(l.seen, q)
		}
	}
	if len(l.seen) > recentMaxNames {
		l.seen = map[string]map[string]time.Time{}
	}
}

// apps returns the processes that resolved domain (or a subdomain) recently.
func (l *recentLog) apps(domain string) []string {
	d := cleanQName(domain)
	if d == "" {
		return nil
	}
	cutoff := time.Now().Add(-recentWindow)
	l.mu.Lock()
	defer l.mu.Unlock()
	found := map[string]bool{}
	for q, procs := range l.seen {
		if q != d && !strings.HasSuffix(q, "."+d) {
			continue
		}
		for proc, at := range procs {
			if at.After(cutoff) {
				found[proc] = true
			}
		}
	}
	out := make([]string, 0, len(found))
	for proc := range found {
		out = append(out, proc)
	}
	sort.Strings(out)
	return out
}

func cleanQName(s string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
}
