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
func TestProbe(t *testing.T) {
	addr, closeFn := startFakeUpstream(t, "9.9.9.9")
	defer closeFn()
	if err := Probe(addr); err != nil {
		t.Fatalf("Probe(live upstream) = %v, want nil", err)
	}

	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dead := pc.LocalAddr().String()
	pc.Close()
	if err := Probe(dead); err == nil {
		t.Error("Probe(closed port) = nil, want error")
	}
}

func TestProbeRefusedIsUnhealthy(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &dns.Server{PacketConn: pc, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, r *dns.Msg) {
		m := new(dns.Msg)
		m.SetRcode(r, dns.RcodeRefused)
		w.WriteMsg(m)
	})}
	go srv.ActivateAndServe()
	defer srv.Shutdown()

	if err := Probe(pc.LocalAddr().String()); err == nil {
		t.Error("Probe(REFUSED server) = nil, want error")
	}
}

// Two custom servers: a dead first one and a REFUSED second one are skipped,
// so the third (live) answers.
func TestCustomDNSFallback(t *testing.T) {
	live, closeLive := startFakeUpstream(t, "9.9.9.9")
	defer closeLive()

	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dead := pc.LocalAddr().String()
	pc.Close()

	rpc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	refuse := &dns.Server{PacketConn: rpc, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, r *dns.Msg) {
		m := new(dns.Msg)
		m.SetRcode(r, dns.RcodeRefused)
		w.WriteMsg(m)
	})}
	go refuse.ActivateAndServe()
	defer refuse.Shutdown()
	refused := rpc.LocalAddr().String()

	cfg := &config.Config{
		CustomDNS:        dead + ", " + refused + ", " + live,
		DefaultUpstreams: []string{dead},
		Rules:            []rules.Rule{{Type: "domain", Value: "chatgpt.com", Enabled: true}},
	}
	_, addr := startProxy(t, cfg, nil)
	if got := query(t, addr, "chatgpt.com"); got.String() != "9.9.9.9" {
		t.Errorf("matched query got %s, want 9.9.9.9 (live custom DNS)", got)
	}

	if err := ProbeAny([]string{dead, refused, live}); err != nil {
		t.Errorf("ProbeAny(dead, refused, live) = %v, want nil", err)
	}
	if err := ProbeAny([]string{dead, refused}); err == nil {
		t.Error("ProbeAny(dead, refused) = nil, want error")
	}
}

// Blacklist mode: listed items bypass the custom DNS, everything else uses it.
func TestBlacklistRouting(t *testing.T) {
	customAddr, closeCustom := startFakeUpstream(t, "9.9.9.9")
	defAddr, closeDef := startFakeUpstream(t, "1.1.1.1")
	t.Cleanup(closeCustom)
	t.Cleanup(closeDef)

	cfg := &config.Config{
		Mode:             config.ModeBlacklist,
		CustomDNS:        customAddr,
		DefaultUpstreams: []string{defAddr},
		Rules:            []rules.Rule{{Type: "domain", Value: "chatgpt.com", Enabled: true}},
	}
	s, addr := startProxy(t, cfg, func(net.Addr) string { return "chrome" })

	if got := query(t, addr, "chatgpt.com"); got.String() != "1.1.1.1" {
		t.Errorf("listed query got %s, want 1.1.1.1 (system DNS)", got)
	}
	if r, _ := s.LastRouteLoad(); r != "default" {
		t.Errorf("route = %q, want default", r)
	}
	if got := query(t, addr, "example.com"); got.String() != "9.9.9.9" {
		t.Errorf("unlisted query got %s, want 9.9.9.9 (custom DNS)", got)
	}
	if r, _ := s.LastRouteLoad(); r != "custom" {
		t.Errorf("route = %q, want custom", r)
	}
}

// Each mode reads only its own list: a whitelist entry must not act as a
// bypass after switching to blacklist, and disabled entries stay on custom.
func TestModeRulesAreSeparated(t *testing.T) {
	customAddr, closeCustom := startFakeUpstream(t, "9.9.9.9")
	defAddr, closeDef := startFakeUpstream(t, "1.1.1.1")
	t.Cleanup(closeCustom)
	t.Cleanup(closeDef)

	cfg := &config.Config{
		Mode:             config.ModeBlacklist,
		CustomDNS:        customAddr,
		DefaultUpstreams: []string{defAddr},
		Rules: []rules.Rule{
			{Type: "domain", Value: "white.example", Mode: "whitelist", Enabled: true},
			{Type: "domain", Value: "bypass.example", Mode: "blacklist", Enabled: true},
			{Type: "domain", Value: "off.example", Mode: "blacklist", Enabled: false},
		},
	}
	_, addr := startProxy(t, cfg, nil)

	if got := query(t, addr, "white.example"); got.String() != "9.9.9.9" {
		t.Errorf("whitelist entry in blacklist mode got %s, want custom DNS", got)
	}
	if got := query(t, addr, "bypass.example"); got.String() != "1.1.1.1" {
		t.Errorf("enabled blacklist entry got %s, want system DNS", got)
	}
	if got := query(t, addr, "off.example"); got.String() != "9.9.9.9" {
		t.Errorf("disabled blacklist entry got %s, want custom DNS", got)
	}
}

// A domain route change must find the apps that resolved it: the proxy
// remembers which process asked for which name (subdomains included).
func TestRecentAppsByDomain(t *testing.T) {
	customAddr, closeCustom := startFakeUpstream(t, "9.9.9.9")
	defAddr, closeDef := startFakeUpstream(t, "1.1.1.1")
	t.Cleanup(closeCustom)
	t.Cleanup(closeDef)

	cfg := &config.Config{
		CustomDNS:        customAddr,
		DefaultUpstreams: []string{defAddr},
	}
	proc := "Cursor"
	s, addr := startProxy(t, cfg, func(net.Addr) string { return proc })

	query(t, addr, "api2.cursor.sh")
	query(t, addr, "cursor.com")
	if got := s.RecentApps("cursor.sh"); len(got) != 1 || got[0] != "cursor" {
		t.Fatalf("RecentApps(cursor.sh) = %v, want [cursor]", got)
	}
	if got := s.RecentApps("CURSOR.COM."); len(got) != 1 || got[0] != "cursor" {
		t.Fatalf("RecentApps must normalize its input: %v", got)
	}
	if got := s.RecentApps("notcursor.sh"); len(got) != 0 {
		t.Errorf("notcursor.sh matched a suffix of cursor.sh: %v", got)
	}

	proc = "chrome"
	query(t, addr, "api2.cursor.sh")
	if got := s.RecentApps("cursor.sh"); len(got) != 2 || got[0] != "chrome" || got[1] != "cursor" {
		t.Errorf("RecentApps = %v, want [chrome cursor]", got)
	}

	// A caching resolver asks for many apps: resetting it would be collateral.
	proc = "svchost"
	query(t, addr, "api2.cursor.sh")
	if got := s.RecentApps("cursor.sh"); len(got) != 2 {
		t.Errorf("resolver tracked as a client: %v", got)
	}

	// Without attribution there is nothing to reset: domain rules still route.
	_, addr2 := startProxy(t, cfg, nil)
	query(t, addr2, "example.com")
	if got := s.RecentApps("example.com"); len(got) != 0 {
		t.Errorf("unattributed query tracked as %v", got)
	}
}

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

	// 5) paused config sends even matched traffic to default
	cfg.Rules = []rules.Rule{{Type: "domain", Value: "chatgpt.com", Enabled: true}}
	cfg.Paused = true
	if got := query(t, addr, "chatgpt.com"); got.String() != "1.1.1.1" {
		t.Errorf("paused query got %s, want 1.1.1.1 (default)", got)
	}
	cfg.Paused = false

	// 6) no proc resolver at all (domain-only mode) still works
	s2, addr2 := startProxy(t, cfg, nil)
	_ = s2
	if got := query(t, addr2, "example.org"); got.String() != "1.1.1.1" {
		t.Errorf("nil-resolver query got %s, want 1.1.1.1", got)
	}
}
