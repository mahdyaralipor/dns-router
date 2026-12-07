package web

import (
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"dnsrouter/internal/attrib"
	"dnsrouter/internal/config"
	"dnsrouter/internal/rules"
)

// handleListApps returns running process names plus installed applications
// (which may not be running) for the app picker. Apps with a desktop icon get
// a URL the browser can fetch lazily.
func (s *Server) handleListApps(w http.ResponseWriter, r *http.Request) {
	type appInfo struct {
		Name  string `json:"name"`
		Label string `json:"label"`
		Icon  string `json:"icon,omitempty"`
	}
	installed := []appInfo{}
	for _, a := range attrib.ListInstalledApps() {
		it := appInfo{Name: a.Name, Label: a.Label}
		if a.IconFile != "" {
			it.Icon = "/api/icon/" + url.PathEscape(a.Name)
		}
		installed = append(installed, it)
	}
	writeJSON(w, 200, map[string]any{
		"apps":      attrib.ListProcesses(),
		"installed": installed,
	})
}

// handleAppIcon serves the desktop icon of an installed app. The name is
// matched against the parsed desktop entries, so the served path is never
// taken from the request.
func (s *Server) handleAppIcon(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	for _, a := range attrib.ListInstalledApps() {
		if strings.EqualFold(a.Name, name) && a.IconFile != "" {
			w.Header().Set("Cache-Control", "public, max-age=3600")
			http.ServeFile(w, r, a.IconFile)
			return
		}
	}
	http.NotFound(w, r)
}

func (s *Server) handleAddRule(w http.ResponseWriter, r *http.Request) {
	var rule rules.Rule
	if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if rule.Type != "app" && rule.Type != "domain" {
		writeJSON(w, 400, map[string]string{"error": "type must be app or domain"})
		return
	}
	if rule.Type == "domain" {
		// People paste "https://site.com/page" — keep the host only.
		rule.Value = rules.CleanDomain(rule.Value)
		if !rules.ValidDomain(rule.Value) {
			writeJSON(w, 400, map[string]string{"error": "invalid domain, use e.g. example.com"})
			return
		}
	} else {
		rule.Value = rules.CleanApp(rule.Value)
	}
	if rule.Value == "" {
		writeJSON(w, 400, map[string]string{"error": "value required"})
		return
	}
	rule.Enabled = true
	c, ok := s.loadFor(w)
	if !ok {
		return
	}
	rule.Mode = c.Mode // new entries land in the list currently on screen
	// Adding a route that already exists in this list must not duplicate it;
	// if the existing one was switched off, adding turns it back on.
	for i := range c.Rules {
		old := &c.Rules[i]
		if old.Type != rule.Type || old.Mode != rule.Mode || !strings.EqualFold(old.Value, rule.Value) {
			continue
		}
		if old.Enabled {
			writeJSON(w, 200, c)
			return
		}
		old.Enabled = true
		if !s.save(w, c) {
			return
		}
		s.resetRoute(c, *old)
		writeJSON(w, 200, c)
		return
	}
	c.Rules = append(c.Rules, rule)
	if !s.save(w, c) {
		return
	}
	s.resetRoute(c, rule)
	writeJSON(w, 200, c)
}

// resetRoute resets the live connections a rule change affects, so the app
// resolves again instead of reusing the old DNS answer. A domain rule is
// resolved by the proxy per query, not per app, so it resets every app that
// recently asked for that domain. Best effort: a failed reset only means the
// app keeps the old path until its own connection or cache ends.
func (s *Server) resetRoute(c *config.Config, rule rules.Rule) int {
	if c.Paused || (rule.Mode != "" && rule.Mode != c.Mode) {
		return 0
	}
	var (
		n   int
		err error
	)
	switch {
	case rule.Type == "app" && s.CloseAppConns != nil:
		n, err = s.CloseAppConns(rule.Value)
	case rule.Type == "domain" && s.CloseDomainConns != nil:
		n, err = s.CloseDomainConns(rule.Value)
	}
	if err != nil {
		log.Printf("reset %s route: %v", rule.Value, err)
	}
	return n
}

// handleToggleRule flips a rule's enabled flag (row switch in the UI). When
// the toggle changes where an app's traffic goes, its open connections are
// reset so the new route applies without restarting the app.
func (s *Server) handleToggleRule(w http.ResponseWriter, r *http.Request) {
	i, err := strconv.Atoi(r.PathValue("i"))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad index"})
		return
	}
	c, ok := s.loadFor(w)
	if !ok {
		return
	}
	if i < 0 || i >= len(c.Rules) {
		writeJSON(w, 404, map[string]string{"error": "no such rule"})
		return
	}
	c.Rules[i].Enabled = !c.Rules[i].Enabled
	rule := c.Rules[i]
	if !s.save(w, c) {
		return
	}
	reset := s.resetRoute(c, rule)
	writeJSON(w, 200, struct {
		*config.Config
		Reset int `json:"reset"`
	}{c, reset})
}

func (s *Server) handleDelRule(w http.ResponseWriter, r *http.Request) {
	i, err := strconv.Atoi(r.PathValue("i"))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad index"})
		return
	}
	c, ok := s.loadFor(w)
	if !ok {
		return
	}
	if i < 0 || i >= len(c.Rules) {
		writeJSON(w, 404, map[string]string{"error": "no such rule"})
		return
	}
	rule := c.Rules[i]
	c.Rules = append(c.Rules[:i], c.Rules[i+1:]...)
	if !s.save(w, c) {
		return
	}
	s.resetRoute(c, rule)
	writeJSON(w, 200, c)
}
