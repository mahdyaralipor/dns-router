// Package proxy is the local DNS server: attributes each query to a process,
// matches rules, and forwards to either the custom DNS or the system default.
package proxy

import (
	"fmt"
	"log"
	"net"
	"strings"
	"sync/atomic"
	"time"

	"github.com/miekg/dns"

	"dnsrouter/internal/config"
	"dnsrouter/internal/rules"
)

// ProcResolver maps a client source address to a process name ("" if unknown).
type ProcResolver func(src net.Addr) string

type Server struct {
	// CfgFn returns the current config; called per query so the web UI can
	// change rules without restarting the proxy.
	CfgFn func() *config.Config
	// ResolveProc attributes a query to a process; may be nil (domain-only rules).
	ResolveProc ProcResolver

	udp *dns.Server
	tcp *dns.Server

	// lastRoute is for tests/debug: "custom" or "default".
	lastRoute atomic.Value

	// recent remembers which apps resolved a name, so a domain route change
	// can reset the apps whose cached answer would keep the old path.
	recent recentLog
}

func (s *Server) LastRoute() string {
	v, _ := s.LastRouteLoad()
	return v
}

func (s *Server) LastRouteLoad() (string, bool) {
	v := s.lastRoute.Load()
	if v == nil {
		return "", false
	}
	return v.(string), true
}

// RecentApps lists the processes that resolved domain (or a subdomain) in the
// last few minutes. The web layer uses it to reset those apps after a domain
// route changes, since they may still reuse the old cached answer.
func (s *Server) RecentApps(domain string) []string { return s.recent.apps(domain) }

// ListenAndServe binds addr for UDP+TCP and blocks until both stop.
func (s *Server) ListenAndServe(addr string) error {
	s.udp = &dns.Server{Addr: addr, Net: "udp", Handler: dns.HandlerFunc(s.handle)}
	s.tcp = &dns.Server{Addr: addr, Net: "tcp", Handler: dns.HandlerFunc(s.handle)}
	errc := make(chan error, 2)
	go func() { errc <- s.udp.ListenAndServe() }()
	go func() { errc <- s.tcp.ListenAndServe() }()
	return <-errc
}

func (s *Server) Shutdown() {
	if s.udp != nil {
		s.udp.Shutdown()
	}
	if s.tcp != nil {
		s.tcp.Shutdown()
	}
}

func (s *Server) handle(w dns.ResponseWriter, r *dns.Msg) {
	if len(r.Question) == 0 {
		return
	}
	q := r.Question[0]
	qname := q.Name

	proc := ""
	if s.ResolveProc != nil {
		proc = s.ResolveProc(w.RemoteAddr())
		s.recent.add(qname, proc)
	}

	cfg := s.CfgFn()
	upstreams := defaultUpstreams
	var customs []string
	paused := false
	var rs []rules.Rule
	mode := config.ModeWhitelist
	if cfg != nil {
		customs = config.SplitUpstreams(cfg.CustomDNS)
		paused = cfg.Paused
		rs = cfg.Rules
		if cfg.Mode != "" {
			mode = cfg.Mode
		}
		if len(cfg.DefaultUpstreams) > 0 {
			upstreams = cfg.DefaultUpstreams
		}
	}
	blacklist := mode == config.ModeBlacklist

	// Whitelist: a listed item → custom. Blacklist: a listed item → system,
	// everything else → custom. Each mode only sees its own list.
	useCustom := len(customs) > 0 && !paused && (rules.Match(rs, mode, proc, qname) != blacklist)
	target := upstreams
	route := "default"
	if useCustom {
		target = customs
		route = "custom"
	}
	s.lastRoute.Store(route)

	resp := s.exchange(r, target)
	if resp == nil {
		// SERVFAIL so the client fails fast instead of hanging.
		resp = new(dns.Msg)
		resp.SetRcode(r, dns.RcodeServerFailure)
	}
	if err := w.WriteMsg(resp); err != nil {
		log.Printf("write to %s: %v", w.RemoteAddr(), err)
	}
}

// Probe checks that upstream really resolves: a REFUSED/SERVFAIL answer is
// not a working DNS, so the UI badge stays honest.
func Probe(upstream string) error {
	m := new(dns.Msg)
	m.SetQuestion("example.com.", dns.TypeA)
	resp := exchangeOne(m, upstream)
	if resp == nil {
		return fmt.Errorf("no answer from %s", upstream)
	}
	if resp.Rcode != dns.RcodeSuccess {
		return fmt.Errorf("%s answered %s", upstream, dns.RcodeToString[resp.Rcode])
	}
	return nil
}

// ProbeAny is Probe over a fallback list: healthy when at least one answers.
func ProbeAny(upstreams []string) error {
	var err error
	for _, up := range upstreams {
		if err = Probe(up); err == nil {
			return nil
		}
	}
	if err == nil {
		err = fmt.Errorf("no upstream configured")
	}
	return err
}

// exchange forwards msg to the first upstream that gives a real answer. A
// REFUSED/SERVFAIL server is treated as unavailable so a second DNS can answer.
func (s *Server) exchange(msg *dns.Msg, upstreams []string) *dns.Msg {
	var last *dns.Msg
	for _, up := range upstreams {
		resp := exchangeOne(msg, up)
		if resp == nil {
			continue
		}
		if resp.Rcode == dns.RcodeServerFailure || resp.Rcode == dns.RcodeRefused {
			last = resp
			continue
		}
		return resp
	}
	return last
}

func exchangeOne(msg *dns.Msg, upstream string) *dns.Msg {
	host, port := upstream, "53"
	if strings.HasPrefix(upstream, "https://") {
		return dohExchange(msg, upstream)
	}
	if h, p, err := net.SplitHostPort(upstream); err == nil {
		host, port = h, p
	}
	addr := net.JoinHostPort(host, port)

	c := &dns.Client{Net: "udp", Timeout: 4 * time.Second}
	resp, _, err := c.Exchange(msg, addr)
	if err != nil {
		return nil
	}
	if resp.Truncated {
		tc := &dns.Client{Net: "tcp", Timeout: 4 * time.Second}
		if r2, _, err := tc.Exchange(msg, addr); err == nil {
			return r2
		}
	}
	return resp
}

// defaultUpstreams is the fallback before config exists (matches this host's LAN DNS).
var defaultUpstreams = []string{"192.168.100.1"}
