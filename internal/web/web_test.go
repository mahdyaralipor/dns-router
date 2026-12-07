package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"dnsrouter/internal/config"
	"dnsrouter/internal/dnsusage"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	return &Server{ConfigPath: path}, path
}

func do(t *testing.T, h http.Handler, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var r *http.Request
	if body != nil {
		b, _ := json.Marshal(body)
		r = httptest.NewRequest(method, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w, out
}

func TestListApps(t *testing.T) {
	s, _ := newTestServer(t)
	w, out := do(t, s.Handler(), "GET", "/api/apps", nil)
	if w.Code != 200 {
		t.Fatalf("GET /api/apps = %d", w.Code)
	}
	if _, ok := out["apps"].([]any); !ok {
		t.Fatalf("apps key missing or not a list: %v", out)
	}
	if _, ok := out["installed"].([]any); !ok {
		t.Fatalf("installed key missing or not a list: %v", out)
	}
}

func TestAddListDeleteRule(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Handler()

	// empty config
	w, out := do(t, h, "GET", "/api/config", nil)
	if w.Code != 200 {
		t.Fatalf("GET /api/config = %d", w.Code)
	}
	if _, ok := out["rules"]; !ok {
		t.Error("initial config should have rules key")
	}

	// add
	w, out = do(t, h, "POST", "/api/rules", map[string]any{"type": "domain", "value": "chatgpt.com"})
	if w.Code != 200 {
		t.Fatalf("add rule = %d: %v", w.Code, out)
	}
	rules := out["rules"].([]any)
	if len(rules) != 1 {
		t.Fatalf("want 1 rule, got %d", len(rules))
	}

	// add invalid type
	w, _ = do(t, h, "POST", "/api/rules", map[string]any{"type": "bogus", "value": "x"})
	if w.Code != 400 {
		t.Errorf("invalid type should 400, got %d", w.Code)
	}

	// delete index 0
	w, out = do(t, h, "DELETE", "/api/rules/0", nil)
	if w.Code != 200 {
		t.Fatalf("delete = %d", w.Code)
	}
	if len(out["rules"].([]any)) != 0 {
		t.Error("rule not deleted")
	}

	// delete out of range
	w, _ = do(t, h, "DELETE", "/api/rules/5", nil)
	if w.Code != 404 {
		t.Errorf("oob delete should 404, got %d", w.Code)
	}
}

func TestRulesAreListedPerMode(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Handler()

	// Whitelist is the default mode, so the first entry joins that list.
	_, out := do(t, h, "POST", "/api/rules", map[string]any{"type": "domain", "value": "white.example"})
	rules := out["rules"].([]any)
	if len(rules) != 1 || rules[0].(map[string]any)["mode"] != "whitelist" {
		t.Fatalf("rule = %v, want mode=whitelist", rules)
	}

	// Switching modes must not repurpose the existing entry.
	do(t, h, "POST", "/api/config", map[string]any{"mode": "blacklist"})
	_, out = do(t, h, "POST", "/api/rules", map[string]any{"type": "domain", "value": "black.example"})
	rules = out["rules"].([]any)
	if len(rules) != 2 {
		t.Fatalf("rules = %v, want 2", rules)
	}
	if rules[0].(map[string]any)["mode"] != "whitelist" || rules[1].(map[string]any)["mode"] != "blacklist" {
		t.Errorf("modes = %v, %v; want whitelist, blacklist", rules[0].(map[string]any)["mode"], rules[1].(map[string]any)["mode"])
	}
}

func TestSaveCustomDNSPersists(t *testing.T) {
	s, path := newTestServer(t)
	h := s.Handler()

	w, out := do(t, h, "POST", "/api/config", map[string]any{"custom_dns": "9.9.9.9"})
	if w.Code != 200 {
		t.Fatalf("save = %d", w.Code)
	}
	if out["custom_dns"] != "9.9.9.9" {
		t.Errorf("custom_dns = %v", out["custom_dns"])
	}

	// persisted on disk
	c, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.CustomDNS != "9.9.9.9" {
		t.Errorf("not persisted: %q", c.CustomDNS)
	}

	// pausing must persist and must not wipe the custom DNS
	w, out = do(t, h, "POST", "/api/config", map[string]any{"paused": true})
	if w.Code != 200 || out["paused"] != true {
		t.Fatalf("pause = %d: %v", w.Code, out)
	}
	if out["custom_dns"] != "9.9.9.9" {
		t.Errorf("pause wiped custom_dns: %v", out["custom_dns"])
	}
	if c, _ := config.Load(path); !c.Paused {
		t.Error("paused not persisted")
	}
}

func TestAddRulePersistsAndOnSavedFires(t *testing.T) {
	s, path := newTestServer(t)
	saved := 0
	s.OnSaved = func(*config.Config) { saved++ }
	h := s.Handler()

	do(t, h, "POST", "/api/rules", map[string]any{"type": "app", "value": "cursor"})
	if saved != 1 {
		t.Errorf("OnSaved fired %d times, want 1", saved)
	}
	c, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Rules) != 1 || c.Rules[0].Value != "cursor" || !c.Rules[0].Enabled {
		t.Errorf("rule not persisted correctly: %+v", c.Rules)
	}
}

func TestPowerTogglesSystemDNS(t *testing.T) {
	s, path := newTestServer(t)
	var calls []bool
	s.SetSystemDNS = func(enabled bool) error {
		calls = append(calls, enabled)
		return nil
	}
	h := s.Handler()

	// Power off → restore the original system DNS.
	w, out := do(t, h, "POST", "/api/config", map[string]any{"paused": true})
	if w.Code != 200 {
		t.Fatalf("pause = %d: %v", w.Code, out)
	}
	if len(calls) != 1 || calls[0] != false {
		t.Fatalf("SetSystemDNS calls = %v, want [false]", calls)
	}
	c, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Paused {
		t.Error("paused not persisted")
	}

	// Power on → install dns-router as the system DNS.
	w, out = do(t, h, "POST", "/api/config", map[string]any{"paused": false})
	if w.Code != 200 {
		t.Fatalf("resume = %d: %v", w.Code, out)
	}
	if len(calls) != 2 || calls[1] != true {
		t.Fatalf("SetSystemDNS calls = %v, want [false true]", calls)
	}

	// Unrelated config saves must not touch the resolver.
	do(t, h, "POST", "/api/config", map[string]any{"custom_dns": "9.9.9.9"})
	if len(calls) != 2 {
		t.Errorf("custom_dns touched system DNS: %v", calls)
	}
}

func TestPowerSystemDNSFailureAborts(t *testing.T) {
	s, path := newTestServer(t)
	s.SetSystemDNS = func(bool) error { return errors.New("denied") }
	saved := 0
	s.OnSaved = func(*config.Config) { saved++ }
	h := s.Handler()

	w, out := do(t, h, "POST", "/api/config", map[string]any{"paused": true})
	if w.Code != 500 {
		t.Fatalf("want 500, got %d: %v", w.Code, out)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("config written despite system DNS failure")
	}
	if saved != 0 {
		t.Error("OnSaved fired despite system DNS failure")
	}
}

func TestPowerRevertsSystemDNSWhenSaveFails(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a non-root Unix user for a read-only config")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"paused":false,"rules":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	s := &Server{ConfigPath: path}
	var calls []bool
	s.SetSystemDNS = func(enabled bool) error {
		calls = append(calls, enabled)
		return nil
	}

	w, _ := do(t, s.Handler(), "POST", "/api/config", map[string]any{"paused": true})
	if w.Code != 500 {
		t.Fatalf("want 500, got %d", w.Code)
	}
	if len(calls) != 2 || calls[0] != false || calls[1] != true {
		t.Errorf("SetSystemDNS calls = %v, want [false true] (restore then revert)", calls)
	}
}

func TestDNSUsageAPI(t *testing.T) {
	s, _ := newTestServer(t)
	s.UsageFn = func() (*dnsusage.Usage, error) {
		return &dnsusage.Usage{UsedBytes: 35961982798, LimitBytes: 322122547200, Percent: 11}, nil
	}

	w, out := do(t, s.Handler(), "GET", "/api/dns-usage", nil)
	if w.Code != 200 || out["ok"] != true {
		t.Fatalf("GET /api/dns-usage = %d: %v", w.Code, out)
	}
	u, ok := out["usage"].(map[string]any)
	if !ok || u["used_bytes"].(float64) != 35961982798 || u["limit_bytes"].(float64) != 322122547200 {
		t.Errorf("usage = %v", out["usage"])
	}
}

func TestDNSUsageSinceConnection(t *testing.T) {
	s, path := newTestServer(t)
	used, rx, tx := int64(1000), int64(800), int64(200)
	s.UsageFn = func() (*dnsusage.Usage, error) {
		return &dnsusage.Usage{UsedBytes: used, RXBytes: rx, TXBytes: tx, LimitBytes: 100000}, nil
	}

	// Power-on seeds the baseline at the current total.
	s.MarkConnected()
	used, rx, tx = 1400, 1100, 300
	_, out := do(t, s.Handler(), "GET", "/api/dns-usage", nil)
	u := out["usage"].(map[string]any)
	if u["since_bytes"].(float64) != 400 || u["since_at"] == nil {
		t.Fatalf("since = %v, want 400 with a timestamp", u)
	}
	if u["since_rx_bytes"].(float64) != 300 || u["since_tx_bytes"].(float64) != 100 {
		t.Errorf("since rx/tx = %v/%v, want 300/100", u["since_rx_bytes"], u["since_tx_bytes"])
	}
	if _, ok := u["last_until"]; ok {
		t.Errorf("last_until = %v, want absent before the first disconnect", u["last_until"])
	}

	// Power-off freezes the window so the totals stay readable afterwards.
	if err := (&config.Config{Paused: true}).Save(path); err != nil {
		t.Fatal(err)
	}
	used, rx, tx = 1600, 1250, 350
	s.DisconnectUsage()
	_, out = do(t, s.Handler(), "GET", "/api/dns-usage", nil)
	u = out["usage"].(map[string]any)
	if _, ok := u["since_at"]; ok {
		t.Errorf("since_at = %v, want absent while off", u["since_at"])
	}
	if u["last_bytes"].(float64) != 600 || u["last_until"] == nil {
		t.Fatalf("last session = %v, want 600 with an end time", u)
	}
	if u["last_rx_bytes"].(float64) != 450 || u["last_tx_bytes"].(float64) != 150 {
		t.Errorf("last rx/tx = %v/%v, want 450/150", u["last_rx_bytes"], u["last_tx_bytes"])
	}

	// Reconnect starts a new window and keeps the finished one for comparison.
	if err := (&config.Config{}).Save(path); err != nil {
		t.Fatal(err)
	}
	used, rx, tx = 1700, 1300, 400
	s.MarkConnected()
	used, rx, tx = 1900, 1450, 450
	_, out = do(t, s.Handler(), "GET", "/api/dns-usage", nil)
	u = out["usage"].(map[string]any)
	if u["since_bytes"].(float64) != 200 || u["since_at"] == nil {
		t.Fatalf("new session = %v, want 200", u)
	}
	if u["since_rx_bytes"].(float64) != 150 || u["since_tx_bytes"].(float64) != 50 {
		t.Errorf("new since rx/tx = %v/%v, want 150/50", u["since_rx_bytes"], u["since_tx_bytes"])
	}
	if u["last_bytes"].(float64) != 600 {
		t.Errorf("previous session = %v, want 600 kept", u["last_bytes"])
	}
}

func TestDNSUsageLastWindowCatchesUp(t *testing.T) {
	s, path := newTestServer(t)
	used, rx, tx := int64(1000), int64(800), int64(200)
	s.UsageFn = func() (*dnsusage.Usage, error) {
		return &dnsusage.Usage{UsedBytes: used, RXBytes: rx, TXBytes: tx, LimitBytes: 100000}, nil
	}

	// The panel is still stale when the switch goes off, so the closed window
	// starts at zero.
	s.MarkConnected()
	if err := (&config.Config{Paused: true}).Save(path); err != nil {
		t.Fatal(err)
	}
	s.DisconnectUsage()

	// The panel batch lands after the disconnect: the closed window must pick it
	// up instead of staying at zero forever.
	used, rx, tx = 1600, 1250, 350
	_, out := do(t, s.Handler(), "GET", "/api/dns-usage", nil)
	u := out["usage"].(map[string]any)
	if u["last_bytes"].(float64) != 600 || u["last_rx_bytes"].(float64) != 450 || u["last_tx_bytes"].(float64) != 150 {
		t.Fatalf("last = %v/%v/%v, want 600/450/150", u["last_bytes"], u["last_rx_bytes"], u["last_tx_bytes"])
	}

	// A reconnect freezes the closed window; the new session counts on its own.
	if err := (&config.Config{}).Save(path); err != nil {
		t.Fatal(err)
	}
	used, rx, tx = 1700, 1300, 400
	s.MarkConnected()
	used, rx, tx = 2600, 2000, 600
	_, out = do(t, s.Handler(), "GET", "/api/dns-usage", nil)
	u = out["usage"].(map[string]any)
	if u["last_bytes"].(float64) != 600 || u["last_rx_bytes"].(float64) != 450 || u["last_tx_bytes"].(float64) != 150 {
		t.Errorf("last after reconnect = %v/%v/%v, want frozen 600/450/150", u["last_bytes"], u["last_rx_bytes"], u["last_tx_bytes"])
	}
	if u["since_bytes"].(float64) != 900 || u["since_rx_bytes"].(float64) != 700 || u["since_tx_bytes"].(float64) != 200 {
		t.Errorf("since = %v/%v/%v, want 900/700/200", u["since_bytes"], u["since_rx_bytes"], u["since_tx_bytes"])
	}
}

func TestDNSUsageAPIUnconfigured(t *testing.T) {
	s, _ := newTestServer(t)
	s.UsageFn = func() (*dnsusage.Usage, error) { return nil, dnsusage.ErrNoEndpoint }

	_, out := do(t, s.Handler(), "GET", "/api/dns-usage", nil)
	if out["ok"] != false || out["reason"] != "unconfigured" {
		t.Errorf("response = %v, want ok=false reason=unconfigured", out)
	}
}

func TestDNSUsageAPIWithoutToken(t *testing.T) {
	s, _ := newTestServer(t)
	s.UsageFn = func() (*dnsusage.Usage, error) { return nil, dnsusage.ErrNoToken }

	_, out := do(t, s.Handler(), "GET", "/api/dns-usage", nil)
	if out["ok"] != false || out["reason"] != "no_token" {
		t.Errorf("response = %v, want ok=false reason=no_token", out)
	}
}

func TestIndexServed(t *testing.T) {
	s, _ := newTestServer(t)
	w, _ := do(t, s.Handler(), "GET", "/", nil)
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("DNS Router")) {
		t.Errorf("index = %d", w.Code)
	}
	// The header must show the served logo, not a stale inline copy.
	if !bytes.Contains(w.Body.Bytes(), []byte(`<img src="/logo.svg"`)) {
		t.Error("header logo does not use /logo.svg")
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

// Re-adding the same route updates the existing entry instead of duplicating
// it: an enabled one is a no-op, a switched-off one comes back on.
func TestAddRuleIsIdempotent(t *testing.T) {
	s, path := newTestServer(t)
	h := s.Handler()

	_, out := do(t, h, "POST", "/api/rules", map[string]any{"type": "app", "value": "chrome"})
	_, out = do(t, h, "POST", "/api/rules", map[string]any{"type": "app", "value": "chrome"})
	if n := len(out["rules"].([]any)); n != 1 {
		t.Fatalf("duplicate add left %d rules, want 1", n)
	}

	do(t, h, "POST", "/api/rules/0/toggle", nil)
	_, out = do(t, h, "POST", "/api/rules", map[string]any{"type": "app", "value": "chrome"})
	rs := out["rules"].([]any)
	if len(rs) != 1 || rs[0].(map[string]any)["enabled"] != true {
		t.Fatalf("re-add should enable one rule, got %v", rs)
	}
	c, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Rules) != 1 || !c.Rules[0].Enabled {
		t.Errorf("re-add not persisted: %+v", c.Rules)
	}

	// The other list keeps its own route.
	do(t, h, "POST", "/api/config", map[string]any{"mode": "blacklist"})
	_, out = do(t, h, "POST", "/api/rules", map[string]any{"type": "app", "value": "chrome"})
	if n := len(out["rules"].([]any)); n != 2 {
		t.Errorf("other-mode add = %d rules, want 2", n)
	}
}

func TestAppIconMissing(t *testing.T) {
	s, _ := newTestServer(t)
	w, _ := do(t, s.Handler(), "GET", "/api/icon/no-such-app", nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("missing icon = %d, want 404", w.Code)
	}
}

func TestToggleRule(t *testing.T) {
	s, path := newTestServer(t)
	h := s.Handler()

	do(t, h, "POST", "/api/rules", map[string]any{"type": "domain", "value": "chatgpt.com"})

	w, out := do(t, h, "POST", "/api/rules/0/toggle", nil)
	if w.Code != 200 {
		t.Fatalf("toggle = %d: %v", w.Code, out)
	}
	if rs := out["rules"].([]any); rs[0].(map[string]any)["enabled"] != false {
		t.Errorf("enabled should flip to false: %v", rs[0])
	}
	c, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Rules[0].Enabled {
		t.Error("toggle not persisted")
	}
	if w, _ := do(t, h, "POST", "/api/rules/5/toggle", nil); w.Code != 404 {
		t.Errorf("oob toggle should 404, got %d", w.Code)
	}
}

// A toggle resets an app's live connections only when it actually changes
// that app's route: app rules in the active list, with the power on. (Domain
// rules reset through CloseDomainConns, covered by TestRuleChangesResetConnections.)
func TestToggleResetsActiveAppConnections(t *testing.T) {
	s, _ := newTestServer(t)
	var reset []string
	s.CloseAppConns = func(app string) (int, error) {
		reset = append(reset, app)
		return 1, nil
	}
	h := s.Handler()

	// cursor: whitelist (active by default), so the toggle resets it.
	do(t, h, "POST", "/api/rules", map[string]any{"type": "app", "value": "cursor"})
	reset = nil // adding a route resets too; measure the toggle itself
	w, out := do(t, h, "POST", "/api/rules/0/toggle", nil)
	if w.Code != 200 || out["reset"].(float64) != 1 {
		t.Fatalf("toggle = %d %v, want reset=1", w.Code, out)
	}
	if len(reset) != 1 || reset[0] != "cursor" {
		t.Fatalf("reset = %v, want [cursor]", reset)
	}

	// A domain rule goes through the domain hook, not the app one.
	do(t, h, "POST", "/api/rules", map[string]any{"type": "domain", "value": "example.com"})
	reset = nil
	do(t, h, "POST", "/api/rules/1/toggle", nil)
	if len(reset) != 0 {
		t.Errorf("domain toggle reset %v", reset)
	}

	// vlc: blacklist, which is active after the mode switch.
	do(t, h, "POST", "/api/config", map[string]any{"mode": "blacklist"})
	do(t, h, "POST", "/api/rules", map[string]any{"type": "app", "value": "vlc"})
	reset = nil
	do(t, h, "POST", "/api/rules/2/toggle", nil)
	if len(reset) != 1 || reset[0] != "vlc" {
		t.Fatalf("reset = %v, want [vlc]", reset)
	}

	// cursor's rule lives in the inactive whitelist now.
	reset = nil
	do(t, h, "POST", "/api/rules/0/toggle", nil)
	if len(reset) != 0 {
		t.Errorf("inactive-list toggle reset %v", reset)
	}

	// Paused means every route falls back to the system DNS anyway.
	do(t, h, "POST", "/api/config", map[string]any{"paused": true})
	reset = nil
	do(t, h, "POST", "/api/rules/2/toggle", nil)
	if len(reset) != 0 {
		t.Errorf("paused toggle reset %v", reset)
	}
}

// Every route change resets the connections it affects, not only the switch:
// app rules reset that app, domain rules reset the apps that resolved the
// domain, and adding or deleting a route is a route change too.
func TestRuleChangesResetConnections(t *testing.T) {
	s, _ := newTestServer(t)
	var apps, domains []string
	s.CloseAppConns = func(app string) (int, error) {
		apps = append(apps, app)
		return 1, nil
	}
	s.CloseDomainConns = func(domain string) (int, error) {
		domains = append(domains, domain)
		return 1, nil
	}
	h := s.Handler()

	// Adding a route applies it now, not at the app's next restart.
	do(t, h, "POST", "/api/rules", map[string]any{"type": "domain", "value": "cursor.sh"})
	if len(domains) != 1 || domains[0] != "cursor.sh" {
		t.Fatalf("add domain reset %v, want [cursor.sh]", domains)
	}
	do(t, h, "POST", "/api/rules", map[string]any{"type": "app", "value": "cursor"})
	if len(apps) != 1 || apps[0] != "cursor" {
		t.Fatalf("add app reset %v, want [cursor]", apps)
	}

	// Toggling a domain route resets the apps that recently resolved it.
	do(t, h, "POST", "/api/rules/0/toggle", nil)
	if len(domains) != 2 || domains[1] != "cursor.sh" {
		t.Errorf("toggle domain reset %v", domains)
	}

	// Deleting a route takes it out of effect for live connections too.
	do(t, h, "DELETE", "/api/rules/0", nil)
	if len(domains) != 3 {
		t.Errorf("delete domain reset %v", domains)
	}
	do(t, h, "DELETE", "/api/rules/0", nil)
	if len(apps) != 2 || apps[1] != "cursor" {
		t.Errorf("delete app reset %v", apps)
	}
}

// A pasted URL becomes a plain domain; a bare label is rejected.
func TestAddRuleNormalizesDomain(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Handler()

	w, out := do(t, h, "POST", "/api/rules", map[string]any{"type": "domain", "value": "https://WhatIsMyIPAddress.com/page?x=1"})
	if w.Code != 200 {
		t.Fatalf("add = %d: %v", w.Code, out)
	}
	if got := out["rules"].([]any)[0].(map[string]any)["value"]; got != "whatismyipaddress.com" {
		t.Errorf("stored %q, want whatismyipaddress.com", got)
	}

	if w, _ := do(t, h, "POST", "/api/rules", map[string]any{"type": "domain", "value": "whatismyipaddress"}); w.Code != 400 {
		t.Errorf("bare label should 400, got %d", w.Code)
	}
}

func TestSaveNormalizesDNSList(t *testing.T) {
	s, path := newTestServer(t)
	w, out := do(t, s.Handler(), "POST", "/api/config", map[string]any{"custom_dns": " 1.1.1.1 ,8.8.8.8 "})
	if w.Code != 200 {
		t.Fatalf("save = %d: %v", w.Code, out)
	}
	if got := out["custom_dns"]; got != "1.1.1.1, 8.8.8.8" {
		t.Errorf("custom_dns = %q, want %q", got, "1.1.1.1, 8.8.8.8")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var c config.Config
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if c.CustomDNS != "1.1.1.1, 8.8.8.8" {
		t.Errorf("saved custom_dns = %q", c.CustomDNS)
	}
}

func TestSaveUsageURLFollowsDNSSwitch(t *testing.T) {
	s, _ := newTestServer(t)

	// A panel URL without a scheme gets https and is kept for that service.
	if w, out := do(t, s.Handler(), "POST", "/api/config", map[string]any{"custom_dns": "1.1.1.1", "usage_url": "panel.example.com"}); w.Code != 200 {
		t.Fatalf("seed = %d: %v", w.Code, out)
	}
	_, out := do(t, s.Handler(), "POST", "/api/config", map[string]any{"custom_dns": "1.1.1.1", "usage_url": "https://panel.example.com"})
	if out["usage_url"] != "https://panel.example.com" {
		t.Errorf("usage_url with same DNS = %v", out["usage_url"])
	}

	// Switching DNS while still sending the old panel must drop it.
	_, out = do(t, s.Handler(), "POST", "/api/config", map[string]any{"custom_dns": "9.9.9.9", "usage_url": "https://panel.example.com"})
	if got := out["usage_url"]; got != nil && got != "" {
		t.Errorf("usage_url after switch = %v, want empty", got)
	}

	// A panel supplied for the new service is kept.
	_, out = do(t, s.Handler(), "POST", "/api/config", map[string]any{"custom_dns": "8.8.8.8", "usage_url": "https://other.example.com/"})
	if out["usage_url"] != "https://other.example.com" {
		t.Errorf("usage_url with switch = %v", out["usage_url"])
	}

	if w, _ := do(t, s.Handler(), "POST", "/api/config", map[string]any{"usage_url": "ftp://nope"}); w.Code != 400 {
		t.Errorf("ftp usage_url = %d, want 400", w.Code)
	}
}

func TestSaveMode(t *testing.T) {
	s, path := newTestServer(t)
	w, out := do(t, s.Handler(), "POST", "/api/config", map[string]any{"mode": "blacklist"})
	if w.Code != 200 {
		t.Fatalf("save mode = %d: %v", w.Code, out)
	}
	if out["mode"] != "blacklist" {
		t.Errorf("mode = %v, want blacklist", out["mode"])
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var c config.Config
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if c.Mode != config.ModeBlacklist {
		t.Errorf("saved mode = %q", c.Mode)
	}

	if w, _ := do(t, s.Handler(), "POST", "/api/config", map[string]any{"mode": "sideways"}); w.Code != 400 {
		t.Errorf("invalid mode = %d, want 400", w.Code)
	}
}

func TestHealthWithoutDNS(t *testing.T) {
	s, _ := newTestServer(t)
	w, out := do(t, s.Handler(), "GET", "/api/health", nil)
	if w.Code != 200 || out["ok"] != false || out["reason"] != "no_dns" {
		t.Errorf("health = %d: %v", w.Code, out)
	}
}

// A config written by an older build with pasted URLs is served cleaned.
func TestLegacyRuleValuesCleanedOnRead(t *testing.T) {
	s, path := newTestServer(t)
	legacy := `{"custom_dns":"1.1.1.1","rules":[{"type":"domain","value":"https://WhatIsMyIPAddress.com/x/","enabled":true}]}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	_, out := do(t, s.Handler(), "GET", "/api/config", nil)
	if got := out["rules"].([]any)[0].(map[string]any)["value"]; got != "whatismyipaddress.com" {
		t.Errorf("served %q, want whatismyipaddress.com", got)
	}
}

// Ensure empty config file dir creation works (config.Save path).
func TestConfigDirCreated(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "etc")
	p := filepath.Join(dir, "config.json")
	c := &config.Config{CustomDNS: "1.1.1.1"}
	if err := c.Save(p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
}
