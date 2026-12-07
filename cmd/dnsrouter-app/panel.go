package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"dnsrouter/internal/config"
	"dnsrouter/internal/dnsusage"
	"dnsrouter/internal/rules"
)

// panel talks to the local service API. Both native frontends share it, so the
// GTK and Win32 windows behave the same.
type panel struct {
	base string
	hc   *http.Client
}

func newPanel(base string) *panel {
	return &panel{base: base, hc: &http.Client{Timeout: 10 * time.Second}}
}

func (p *panel) do(method, path string, body, out any) error {
	var r *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	} else {
		r = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, p.base+path, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := p.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		if e.Error != "" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (p *panel) config() (*config.Config, error) {
	var c config.Config
	err := p.do(http.MethodGet, "/api/config", nil, &c)
	return &c, err
}

// health runs a real DNS probe in the service; it is slow when the upstream is
// dead, so callers keep it off the UI thread.
func (p *panel) health() (bool, error) {
	var h struct {
		OK bool `json:"ok"`
	}
	err := p.do(http.MethodGet, "/api/health", nil, &h)
	return h.OK, err
}

// update sends only the given fields; the service keeps the rest as-is.
func (p *panel) update(fields map[string]any) (*config.Config, error) {
	var c config.Config
	err := p.do(http.MethodPost, "/api/config", fields, &c)
	return &c, err
}

type appInfo struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Icon  string `json:"icon,omitempty"`
}

type appsResponse struct {
	Apps      []string  `json:"apps"`
	Installed []appInfo `json:"installed"`
}

func (p *panel) apps() (*appsResponse, error) {
	var a appsResponse
	err := p.do(http.MethodGet, "/api/apps", nil, &a)
	return &a, err
}

func (p *panel) addRule(kind, value string) (*config.Config, error) {
	var c config.Config
	err := p.do(http.MethodPost, "/api/rules", map[string]string{"type": kind, "value": value}, &c)
	return &c, err
}

func (p *panel) toggleRule(i int) (*config.Config, int, error) {
	var r struct {
		config.Config
		Reset int `json:"reset"`
	}
	err := p.do(http.MethodPost, fmt.Sprintf("/api/rules/%d/toggle", i), nil, &r)
	return &r.Config, r.Reset, err
}

func (p *panel) deleteRule(i int) (*config.Config, error) {
	var c config.Config
	err := p.do(http.MethodDelete, fmt.Sprintf("/api/rules/%d", i), nil, &c)
	return &c, err
}

type usageResponse struct {
	OK     bool            `json:"ok"`
	Reason string          `json:"reason"`
	Error  string          `json:"error"`
	Usage  *dnsusage.Usage `json:"usage"`
}

func (p *panel) usage() (*usageResponse, error) {
	var u usageResponse
	err := p.do(http.MethodGet, "/api/dns-usage", nil, &u)
	return &u, err
}

// --- shared view logic -----------------------------------------------------

const (
	healthPending = iota
	healthOK
	healthBad
)

func isBlacklist(c *config.Config) bool {
	return c != nil && c.Mode == config.ModeBlacklist
}

// toCustom reports whether the rule sends its traffic to the custom DNS when
// the power is on. Blacklist inverts it: only listed names stay on the system.
func toCustom(c *config.Config, r rules.Rule) bool {
	return c != nil && c.CustomDNS != "" && r.Enabled != isBlacklist(c)
}

func stateText(c *config.Config, health int) string {
	switch {
	case c == nil || c.CustomDNS == "":
		return "تنظیم نشده"
	case c.Paused:
		return "خاموش"
	case health == healthBad:
		return "قطع"
	case health == healthOK:
		return "متصل"
	}
	return "بررسی…"
}

func hintText(c *config.Config, health int) string {
	switch {
	case c == nil || c.CustomDNS == "":
		return "بدون DNS سفارشی، همه‌چیز از DNS سیستم می‌رود."
	case c.Paused:
		return "پاور خاموش است؛ ترافیک از DNS سیستم رد می‌شود."
	case health == healthBad:
		return "این DNS جواب نمی‌دهد؛ مسیرها کار نمی‌کنند."
	case isBlacklist(c):
		return "همه‌ی ترافیک از این سرور می‌رود، به‌جز موارد لیست‌شده."
	}
	return "ترافیک موارد انتخاب‌شده از این سرور عبور می‌کند."
}

func ruleTarget(c *config.Config, r rules.Rule) string {
	if !toCustom(c, r) {
		return "DNS سیستم"
	}
	if c.Paused {
		return "DNS سیستم · پاور خاموش"
	}
	if isBlacklist(c) {
		return "از DNS شما · خارج از لیست سیاه"
	}
	return "از DNS شما"
}

// activeRules counts enabled entries in the list currently shown.
func activeRules(c *config.Config) int {
	if c == nil {
		return 0
	}
	n := 0
	for _, r := range c.Rules {
		if r.Enabled && (r.Mode == "" || r.Mode == c.Mode) {
			n++
		}
	}
	return n
}

func countText(c *config.Config) string {
	if isBlacklist(c) {
		return "لیست سیاه · " + fa(int64(activeRules(c))) + " مسیر روشن"
	}
	return fa(int64(activeRules(c))) + " مسیر فعال"
}

func sysText(c *config.Config) string {
	switch {
	case c != nil && c.Paused:
		return "همهٔ ترافیک · پاور خاموش"
	case isBlacklist(c):
		return "فقط مسیرهای روشن لیست سیاه"
	}
	return "بقیه ترافیک · بدون هیچ تغییری"
}

func appName(labels map[string]string, r rules.Rule) string {
	if r.Type != "app" {
		return r.Value
	}
	if v := labels[strings.ToLower(r.Value)]; v != "" {
		return v
	}
	return r.Value
}

// ruleRow is one visible row of the rules list. Index is the position in the
// config's rule slice, not in the filtered list.
type ruleRow struct {
	Index  int
	Rule   rules.Rule
	Name   string
	Kind   string
	Target string
	Meta   string
}

// ruleRows applies the mode and type filters. Empty Mode is a legacy entry and
// belongs to every list.
func ruleRows(c *config.Config, filter string, labels map[string]string) []ruleRow {
	if c == nil {
		return nil
	}
	out := []ruleRow{}
	for i, r := range c.Rules {
		if r.Mode != "" && r.Mode != c.Mode {
			continue
		}
		if filter == "app" || filter == "domain" {
			if r.Type != filter {
				continue
			}
		}
		kind := "سایت"
		if r.Type == "app" {
			kind = "برنامه"
		}
		target := ruleTarget(c, r)
		out = append(out, ruleRow{
			Index: i, Rule: r, Name: appName(labels, r),
			Kind: kind, Target: target, Meta: kind + " · " + target,
		})
	}
	return out
}

// appStates maps a process name to its route in the current list: "on" when a
// rule is enabled, "off" when it exists but was switched off.
func appStates(c *config.Config) map[string]string {
	st := map[string]string{}
	if c == nil {
		return st
	}
	for _, r := range c.Rules {
		if r.Type != "app" || (r.Mode != "" && r.Mode != c.Mode) {
			continue
		}
		k := strings.ToLower(r.Value)
		if r.Enabled {
			st[k] = "on"
		} else if st[k] != "on" {
			st[k] = "off"
		}
	}
	return st
}

// appRow is one entry the app picker shows. Group is "running", "installed" or
// "process"; State is "", "on" or "off".
type appRow struct {
	Name, Label, Group, State string
}

// appRows merges running processes with installed desktop entries, like the
// old panel did: friendly titles first, bare processes last.
func appRows(a *appsResponse, c *config.Config) []appRow {
	if a == nil {
		return nil
	}
	st := appStates(c)
	installed := map[string]appInfo{}
	for _, it := range a.Installed {
		installed[strings.ToLower(it.Name)] = it
	}
	running := map[string]bool{}
	out := []appRow{}
	for _, n := range a.Apps {
		running[strings.ToLower(n)] = true
		if it, ok := installed[strings.ToLower(n)]; ok {
			out = append(out, appRow{Name: n, Label: it.Label, Group: "running", State: st[strings.ToLower(n)]})
		} else {
			out = append(out, appRow{Name: n, Group: "process", State: st[strings.ToLower(n)]})
		}
	}
	for _, it := range a.Installed {
		if running[strings.ToLower(it.Name)] {
			continue
		}
		out = append(out, appRow{Name: it.Name, Label: it.Label, Group: "installed", State: st[strings.ToLower(it.Name)]})
	}
	return out
}

// --- usage formatting ------------------------------------------------------

var persianDigits = strings.NewReplacer(
	"0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴",
	"5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹",
	".", "٫",
)

func fa(n int64) string {
	return strings.NewReplacer(
		"0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴",
		"5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹",
	).Replace(fmt.Sprint(n))
}

func formatGB(n int64) string {
	return persianDigits.Replace(fmt.Sprintf("%.1f", float64(n)/(1<<30))) + " گیگ"
}

func formatBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return persianDigits.Replace(fmt.Sprintf("%.1f", float64(n)/(1<<30))) + " گیگ"
	case n >= 1<<20:
		return persianDigits.Replace(fmt.Sprintf("%.1f", float64(n)/(1<<20))) + " مگ"
	case n >= 1<<10:
		return persianDigits.Replace(fmt.Sprintf("%.0f", float64(n)/(1<<10))) + " کیلو"
	}
	return fa(n) + " بایت"
}

// usageView is everything the usage card shows; zero Visible means the card is
// hidden (no panel configured).
type usageView struct {
	Visible     bool
	Message     string
	Percent     int
	Used, Limit string
	Connections string
	Days        string
	RX, TX      string
	RXLabel     string
	TXLabel     string
	Session     string
}

func hm(t *time.Time) string {
	if t == nil {
		return "—"
	}
	return persianDigits.Replace(t.Local().Format("15:04"))
}

func usageViewFor(r *usageResponse) usageView {
	v := usageView{}
	if r == nil || !r.OK {
		if r != nil && r.Reason == "unconfigured" {
			return v
		}
		v.Visible = true
		if r != nil && r.Reason == "no_token" {
			v.Message = "توکن پنل مصرف تنظیم نشده است. فایل dns-token را کنار config.json بگذار."
		} else {
			v.Message = "خواندن مصرف از پنل سرویس DNS ممکن نشد."
		}
		v.Percent = 0
		v.Used = "—"
		v.Limit = ""
		v.RX, v.TX = "—", "—"
		v.RXLabel, v.TXLabel = "دریافت", "ارسال"
		v.Session = "سرویس DNS سفارشی"
		v.Days, v.Connections = "—", "—"
		return v
	}
	u := r.Usage
	if u == nil {
		return usageView{}
	}
	v.Visible = true
	v.Used = formatGB(u.UsedBytes)
	v.Limit = "از " + formatGB(u.LimitBytes)
	v.Percent = max(0, min(100, u.Percent))
	v.Connections = fa(int64(u.Connections))
	if u.PeriodEnd.IsZero() {
		v.Days = "—"
	} else {
		days := int(time.Until(u.PeriodEnd).Hours() / 24)
		if days < 0 {
			days = 0
		} else if time.Until(u.PeriodEnd) > time.Duration(days)*24*time.Hour {
			days++
		}
		v.Days = fa(int64(days)) + " روز"
	}
	conn := u.SinceAt != nil
	last := !conn && u.LastUntil != nil
	switch {
	case conn:
		v.RX, v.TX = formatBytes(u.SinceRXBytes), formatBytes(u.SinceTXBytes)
		v.RXLabel, v.TXLabel = "دریافت این اتصال", "ارسال این اتصال"
		v.Session = "متصل از " + hm(u.SinceAt)
	case last:
		v.RX, v.TX = formatBytes(u.LastRXBytes), formatBytes(u.LastTXBytes)
		v.RXLabel, v.TXLabel = "دریافت آخرین اتصال", "ارسال آخرین اتصال"
		v.Session = "آخرین اتصال: " + hm(u.LastSince) + " تا " + hm(u.LastUntil)
		if u.LastRXBytes+u.LastTXBytes == 0 {
			v.Session += " · در انتظار به‌روزرسانی پنل"
		}
	default:
		v.RX, v.TX = formatBytes(0), formatBytes(0)
		v.RXLabel, v.TXLabel = "دریافت", "ارسال"
		v.Session = "سرویس DNS سفارشی"
	}
	return v
}
