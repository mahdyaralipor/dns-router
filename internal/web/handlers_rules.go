package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"dnsrouter/internal/attrib"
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
		s.saveAndRespond(w, c)
		return
	}
	c.Rules = append(c.Rules, rule)
	s.saveAndRespond(w, c)
}

// handleToggleRule flips a rule's enabled flag (row switch in the UI).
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
	s.saveAndRespond(w, c)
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
	c.Rules = append(c.Rules[:i], c.Rules[i+1:]...)
	s.saveAndRespond(w, c)
}
