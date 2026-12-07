package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"dnsrouter/internal/config"
	"dnsrouter/internal/dnsusage"
	"dnsrouter/internal/rules"
)

func testPanel(t *testing.T, h http.HandlerFunc) *panel {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return newPanel(srv.URL)
}

func TestPanelReadsConfigAndHealth(t *testing.T) {
	p := testPanel(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/config":
			json.NewEncoder(w).Encode(config.Config{
				CustomDNS: "1.1.1.1", Mode: config.ModeBlacklist, Paused: true,
				Rules: []rules.Rule{{Type: "domain", Value: "a.com", Enabled: true}},
			})
		case "/api/health":
			io.WriteString(w, `{"ok":true}`)
		default:
			http.NotFound(w, r)
		}
	})
	c, err := p.config()
	if err != nil {
		t.Fatal(err)
	}
	if c.CustomDNS != "1.1.1.1" || c.Mode != config.ModeBlacklist || !c.Paused || len(c.Rules) != 1 {
		t.Fatalf("config = %+v", c)
	}
	ok, err := p.health()
	if err != nil || !ok {
		t.Fatalf("health = %v, %v", ok, err)
	}
}

func TestPanelUpdateSendsOnlyGivenFields(t *testing.T) {
	var got map[string]any
	p := testPanel(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/config" {
			http.NotFound(w, r)
			return
		}
		json.NewDecoder(r.Body).Decode(&got)
		json.NewEncoder(w).Encode(config.Config{CustomDNS: "9.9.9.9"})
	})
	c, err := p.update(map[string]any{"paused": false})
	if err != nil {
		t.Fatal(err)
	}
	if c.CustomDNS != "9.9.9.9" {
		t.Fatalf("config = %+v", c)
	}
	if len(got) != 1 || got["paused"] != false {
		t.Fatalf("body = %v, want only paused", got)
	}
}

func TestPanelRuleCalls(t *testing.T) {
	var paths []string
	p := testPanel(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/api/rules":
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			if body["type"] != "app" || body["value"] != "cursor" {
				t.Errorf("add body = %v", body)
			}
			json.NewEncoder(w).Encode(config.Config{})
		case "/api/rules/3/toggle":
			io.WriteString(w, `{"custom_dns":"x","reset":2}`)
		case "/api/rules/4":
			json.NewEncoder(w).Encode(config.Config{})
		default:
			http.NotFound(w, r)
		}
	})
	if _, err := p.addRule("app", "cursor"); err != nil {
		t.Fatal(err)
	}
	c, reset, err := p.toggleRule(3)
	if err != nil {
		t.Fatal(err)
	}
	if reset != 2 || c.CustomDNS != "x" {
		t.Fatalf("toggle = %+v reset=%d", c, reset)
	}
	if _, err := p.deleteRule(4); err != nil {
		t.Fatal(err)
	}
	want := []string{"POST /api/rules", "POST /api/rules/3/toggle", "DELETE /api/rules/4"}
	if strings.Join(paths, ",") != strings.Join(want, ",") {
		t.Fatalf("calls = %v, want %v", paths, want)
	}
}

func TestPanelReportsServiceError(t *testing.T) {
	p := testPanel(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":"دامنه نامعتبر است"}`)
	})
	if _, err := p.addRule("domain", "??"); err == nil || err.Error() != "دامنه نامعتبر است" {
		t.Fatalf("err = %v", err)
	}
}

func TestPanelUsage(t *testing.T) {
	now := time.Now()
	p := testPanel(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(usageResponse{OK: true, Usage: &dnsusage.Usage{
			UsedBytes: 1 << 30, LimitBytes: 2 << 30, Percent: 50, Connections: 7,
			PeriodEnd: now.Add(48 * time.Hour), SinceAt: &now,
			SinceRXBytes: 1 << 20, SinceTXBytes: 2 << 20,
		}})
	})
	r, err := p.usage()
	if err != nil || !r.OK || r.Usage == nil {
		t.Fatalf("usage = %+v, %v", r, err)
	}
	v := usageViewFor(r)
	if !v.Visible || v.Percent != 50 || v.Connections != "۷" || !strings.Contains(v.Used, "گیگ") {
		t.Fatalf("view = %+v", v)
	}
	if v.RXLabel != "دریافت این اتصال" || !strings.HasPrefix(v.Session, "متصل از ") {
		t.Fatalf("session = %q rx = %q", v.Session, v.RXLabel)
	}
}

func TestUsageViewHidesUnconfiguredAndExplainsNoToken(t *testing.T) {
	if v := usageViewFor(&usageResponse{Reason: "unconfigured"}); v.Visible {
		t.Fatal("unconfigured usage must hide the card")
	}
	v := usageViewFor(&usageResponse{Reason: "no_token"})
	if !v.Visible || !strings.Contains(v.Message, "dns-token") || v.Used != "—" {
		t.Fatalf("no_token view = %+v", v)
	}
}

func TestRuleRowsFiltersModeAndType(t *testing.T) {
	c := &config.Config{Mode: config.ModeWhitelist, CustomDNS: "1.1.1.1", Rules: []rules.Rule{
		{Type: "domain", Value: "a.com", Mode: config.ModeWhitelist, Enabled: true},
		{Type: "app", Value: "cursor", Mode: config.ModeWhitelist, Enabled: false},
		{Type: "domain", Value: "b.com", Mode: config.ModeBlacklist, Enabled: true},
		{Type: "domain", Value: "legacy.com", Enabled: true},
	}}
	all := ruleRows(c, "all", nil)
	if len(all) != 3 {
		t.Fatalf("all rows = %d, want 3 (blacklist rule hidden)", len(all))
	}
	apps := ruleRows(c, "app", nil)
	if len(apps) != 1 || apps[0].Name != "cursor" || apps[0].Kind != "برنامه" {
		t.Fatalf("app rows = %+v", apps)
	}
	domains := ruleRows(c, "domain", nil)
	if len(domains) != 2 {
		t.Fatalf("domain rows = %+v", domains)
	}
}

func TestRuleTargetFollowsModeAndPower(t *testing.T) {
	on := &config.Config{CustomDNS: "1.1.1.1", Mode: config.ModeWhitelist}
	enabled := rules.Rule{Enabled: true}
	if toCustom(on, enabled) != true || ruleTarget(on, enabled) != "از DNS شما" {
		t.Fatalf("whitelist enabled: toCustom=%v target=%q", toCustom(on, enabled), ruleTarget(on, enabled))
	}

	off := &config.Config{CustomDNS: "1.1.1.1", Mode: config.ModeBlacklist}
	if !toCustom(off, rules.Rule{Enabled: false}) || !strings.Contains(ruleTarget(off, rules.Rule{Enabled: false}), "خارج از لیست سیاه") {
		t.Fatal("blacklist: a disabled rule should use the custom DNS")
	}
	if toCustom(off, enabled) || ruleTarget(off, enabled) != "DNS سیستم" {
		t.Fatal("blacklist: an enabled rule should use the system DNS")
	}

	paused := &config.Config{CustomDNS: "1.1.1.1", Paused: true, Mode: config.ModeWhitelist}
	if ruleTarget(paused, enabled) != "DNS سیستم · پاور خاموش" {
		t.Fatalf("paused target = %q", ruleTarget(paused, enabled))
	}
	empty := &config.Config{Mode: config.ModeWhitelist}
	if toCustom(empty, enabled) {
		t.Fatal("no custom DNS means every rule stays on the system DNS")
	}
}

func TestStateText(t *testing.T) {
	cases := []struct {
		c      *config.Config
		health int
		want   string
	}{
		{nil, healthOK, "تنظیم نشده"},
		{&config.Config{}, healthOK, "تنظیم نشده"},
		{&config.Config{CustomDNS: "1.1.1.1", Paused: true}, healthBad, "خاموش"},
		{&config.Config{CustomDNS: "1.1.1.1"}, healthPending, "بررسی…"},
		{&config.Config{CustomDNS: "1.1.1.1"}, healthBad, "قطع"},
		{&config.Config{CustomDNS: "1.1.1.1"}, healthOK, "متصل"},
	}
	for _, tc := range cases {
		if got := stateText(tc.c, tc.health); got != tc.want {
			t.Errorf("stateText(%+v, %d) = %q, want %q", tc.c, tc.health, got, tc.want)
		}
	}
}

func TestAppRowsGroupsAndStates(t *testing.T) {
	a := &appsResponse{
		Apps: []string{"cursor", "weird-daemon"},
		Installed: []appInfo{
			{Name: "cursor", Label: "Cursor"},
			{Name: "vlc", Label: "VLC"},
		},
	}
	c := &config.Config{Mode: config.ModeWhitelist, Rules: []rules.Rule{
		{Type: "app", Value: "cursor", Enabled: true},
		{Type: "app", Value: "vlc", Enabled: false},
	}}
	rows := appRows(a, c)
	if len(rows) != 3 {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[0].Name != "cursor" || rows[0].Group != "running" || rows[0].State != "on" || rows[0].Label != "Cursor" {
		t.Fatalf("running row = %+v", rows[0])
	}
	if rows[1].Group != "process" {
		t.Fatalf("bare process row = %+v", rows[1])
	}
	if rows[2].Name != "vlc" || rows[2].Group != "installed" || rows[2].State != "off" {
		t.Fatalf("installed row = %+v", rows[2])
	}
}

func TestFormatting(t *testing.T) {
	if got := fa(1234); got != "۱۲۳۴" {
		t.Errorf("fa = %q", got)
	}
	if got := formatBytes(0); got != "۰ بایت" {
		t.Errorf("formatBytes(0) = %q", got)
	}
	if got := formatBytes(3 << 20); !strings.HasSuffix(got, " مگ") {
		t.Errorf("formatBytes(3MB) = %q", got)
	}
	if got := formatGB(1 << 30); got != "۱٫۰ گیگ" {
		t.Errorf("formatGB(1GB) = %q", got)
	}
}
