package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"dnsrouter/internal/config"
	"dnsrouter/internal/proxy"
)

// cleanUsageURL trims a panel URL and assumes https when the scheme is missing.
func cleanUsageURL(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (strings.ToLower(u.Scheme) != "http" && strings.ToLower(u.Scheme) != "https") || u.Host == "" {
		return "", errors.New("usage_url must be an http(s) URL")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// loadFor loads the config and writes a 500 response when it fails.
func (s *Server) loadFor(w http.ResponseWriter) (*config.Config, bool) {
	c, err := s.load()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return nil, false
	}
	return c, true
}

// saveAndRespond persists c, notifies the proxy and writes the updated config.
func (s *Server) saveAndRespond(w http.ResponseWriter, c *config.Config) {
	if err := c.Save(s.ConfigPath); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if s.OnSaved != nil {
		s.OnSaved(c)
	}
	writeJSON(w, 200, c)
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadFor(w)
	if !ok {
		return
	}
	writeJSON(w, 200, c)
}

// handleHealth asks the custom DNS a real query so the UI can show "متصل"
// only when it actually answers.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	c, ok := s.loadFor(w)
	if !ok {
		return
	}
	dnsAddrs := config.SplitUpstreams(c.CustomDNS)
	if len(dnsAddrs) == 0 {
		writeJSON(w, 200, map[string]any{"ok": false, "reason": "no_dns"})
		return
	}
	if err := proxy.ProbeAny(dnsAddrs); err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "reason": "unreachable"})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// handlePut updates custom_dns and/or paused (fields omitted are left as-is).
func (s *Server) handlePut(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CustomDNS *string `json:"custom_dns"`
		UsageURL  *string `json:"usage_url"`
		Paused    *bool   `json:"paused"`
		Mode      *string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	c, ok := s.loadFor(w)
	if !ok {
		return
	}
	prevPaused := c.Paused
	oldDNS, oldUsage := c.CustomDNS, c.UsageURL
	if body.CustomDNS != nil {
		// Normalize " 1.1.1.1,8.8.8.8 " to "1.1.1.1, 8.8.8.8".
		c.CustomDNS = strings.Join(config.SplitUpstreams(*body.CustomDNS), ", ")
	}
	if body.UsageURL != nil {
		v, err := cleanUsageURL(*body.UsageURL)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		c.UsageURL = v
	}
	// Switching the DNS service must not keep showing the old service's panel:
	// clear it unless the caller picked a different panel in the same request.
	if body.CustomDNS != nil && c.CustomDNS != oldDNS && c.UsageURL == oldUsage {
		c.UsageURL = ""
	}
	if body.Mode != nil {
		if !config.ValidMode(*body.Mode) {
			writeJSON(w, 400, map[string]string{"error": "mode must be whitelist or blacklist"})
			return
		}
		c.Mode = *body.Mode
	}
	if body.Paused != nil {
		// Power on must actually install the system DNS; power off must take it
		// back out. Do this before saving so a failure leaves everything as-is.
		if s.SetSystemDNS != nil {
			if err := s.SetSystemDNS(!*body.Paused); err != nil {
				writeJSON(w, 500, map[string]string{"error": "system DNS: " + err.Error()})
				return
			}
		}
		c.Paused = *body.Paused
	}
	if err := c.Save(s.ConfigPath); err != nil {
		if body.Paused != nil && s.SetSystemDNS != nil {
			_ = s.SetSystemDNS(!prevPaused)
			c.Paused = prevPaused
		}
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if s.OnSaved != nil {
		s.OnSaved(c)
	}
	if body.Paused != nil {
		if *body.Paused {
			s.DisconnectUsage()
		} else {
			go s.MarkConnected()
		}
	}
	writeJSON(w, 200, c)
}
