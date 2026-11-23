// Package proxy is the local DNS server: attributes each query to a process,
// matches rules, and forwards to either the custom DNS or the system default.
package proxy

import (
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
	}

	cfg := s.CfgFn()
	upstreams := defaultUpstreams
	custom := ""
	var rs []rules.Rule
	if cfg != nil {
		custom = strings.TrimSpace(cfg.CustomDNS)
		rs = cfg.Rules
		if len(cfg.DefaultUpstreams) > 0 {
			upstreams = cfg.DefaultUpstreams
		}
	}

	useCustom := custom != "" && rules.Match(rs, proc, qname)
	target := upstreams
	route := "default"
	if useCustom {
		target = []string{custom}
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

// exchange forwards msg to the first upstream that answers (UDP then TCP on truncation).
func (s *Server) exchange(msg *dns.Msg, upstreams []string) *dns.Msg {
	for _, up := range upstreams {
		if resp := exchangeOne(msg, up); resp != nil {
			return resp
		}
	}
	return nil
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
