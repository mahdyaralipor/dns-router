package proxy

import (
	"net"
	"testing"
	"time"

	"github.com/miekg/dns"

	"dnsrouter/internal/config"
	"dnsrouter/internal/rules"
)

// startFakeUpstream runs a tiny DNS server answering A 1.2.3.X, returns (addr, closeFn).
func startFakeUpstream(t *testing.T, ip string) (string, func()) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &dns.Server{PacketConn: pc, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, r *dns.Msg) {
		m := new(dns.Msg)
		m.SetReply(r)
		if len(r.Question) > 0 {
			m.Answer = []dns.RR{&dns.A{
				Hdr: dns.RR_Header{Name: r.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
				A:   net.ParseIP(ip),
			}}
		}
		w.WriteMsg(m)
	})}
	go srv.ActivateAndServe()
	return pc.LocalAddr().String(), func() { srv.Shutdown() }
}

func startProxy(t *testing.T, cfg *config.Config, proc ProcResolver) (*Server, string) {
	t.Helper()
	ln, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.LocalAddr().String()
	s := &Server{
		CfgFn:       func() *config.Config { return cfg },
		ResolveProc: proc,
	}
	s.udp = &dns.Server{PacketConn: ln, Handler: dns.HandlerFunc(s.handle)}
	go s.udp.ActivateAndServe()
	t.Cleanup(s.Shutdown)
	return s, addr
}

func query(t *testing.T, proxyAddr, qname string) net.IP {
	t.Helper()
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(qname), dns.TypeA)
	c := &dns.Client{Net: "udp", Timeout: 3 * time.Second}
	resp, _, err := c.Exchange(m, proxyAddr)
	if err != nil {
		t.Fatalf("query %s: %v", qname, err)
	}
	if len(resp.Answer) == 0 {
		t.Fatalf("no answer for %s", qname)
	}
	a, ok := resp.Answer[0].(*dns.A)
	if !ok {
		t.Fatalf("not an A record: %v", resp.Answer[0])
	}
	return a.A
}

// E2E: matched app/domain → custom DNS; everything else → default upstream.
func TestRoutingEndToEnd(t *testing.T) {
	customAddr, closeCustom := startFakeUpstream(t, "9.9.9.9")
	defAddr, closeDef := startFakeUpstream(t, "1.1.1.1")
	t.Cleanup(closeCustom)
	t.Cleanup(closeDef)

	cfg := &config.Config{
		CustomDNS:        customAddr,
		DefaultUpstreams: []string{defAddr},
		Rules: []rules.Rule{
			{Type: "app", Value: "cursor", Enabled: true},
			{Type: "domain", Value: "chatgpt.com", Enabled: true},
		},
	}

	// Simulated attribution: this test "is" cursor for every query, unless overridden.
	currentProc := "cursor"
	s, addr := startProxy(t, cfg, func(net.Addr) string { return currentProc })

	// 1) app rule → custom
	if got := query(t, addr, "api.openai.com"); got.String() != "9.9.9.9" {
		t.Errorf("app-matched query got %s, want 9.9.9.9 (custom)", got)
	}
	if r, _ := s.LastRouteLoad(); r != "custom" {
		t.Errorf("route = %q, want custom", r)
	}

	// 2) non-matched process + non-matched domain → default
	currentProc = "chrome"
	if got := query(t, addr, "example.com"); got.String() != "1.1.1.1" {
		t.Errorf("unmatched query got %s, want 1.1.1.1 (default)", got)
	}
	if r, _ := s.LastRouteLoad(); r != "default" {
		t.Errorf("route = %q, want default", r)
	}

	// 3) domain rule → custom even from chrome
	if got := query(t, addr, "chatgpt.com"); got.String() != "9.9.9.9" {
		t.Errorf("domain-matched query got %s, want 9.9.9.9 (custom)", got)
	}

	// 4) disabled rules fall through to default
	cfg.Rules = []rules.Rule{{Type: "domain", Value: "chatgpt.com", Enabled: false}}
	if got := query(t, addr, "chatgpt.com"); got.String() != "1.1.1.1" {
		t.Errorf("disabled-rule query got %s, want 1.1.1.1 (default)", got)
	}

	// 5) no proc resolver at all (domain-only mode) still works
	s2, addr2 := startProxy(t, cfg, nil)
	_ = s2
	if got := query(t, addr2, "example.org"); got.String() != "1.1.1.1" {
		t.Errorf("nil-resolver query got %s, want 1.1.1.1", got)
	}
}
