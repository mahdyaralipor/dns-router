// Package web serves the local control UI (127.0.0.1 only) for editing rules.
package web

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strconv"

	"dnsrouter/internal/config"
	"dnsrouter/internal/rules"
)

type Server struct {
	ConfigPath string
	// OnSaved is called after a successful save (e.g. to log).
	OnSaved func(*config.Config)
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	mux.HandleFunc("GET /api/config", s.handleGet)
	mux.HandleFunc("POST /api/config", s.handlePut)
	mux.HandleFunc("POST /api/rules", s.handleAddRule)
	mux.HandleFunc("DELETE /api/rules/{i}", s.handleDelRule)
	return mux
}

// Listen binds to 127.0.0.1 only — the UI is never exposed off-box.
func (s *Server) Listen(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return http.Serve(ln, s.Handler())
}

func (s *Server) load() (*config.Config, error) {
	c, err := config.Load(s.ConfigPath)
	if err != nil {
		if os.IsNotExist(err) {
			return &config.Config{}, nil
		}
		return nil, err
	}
	return c, nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	c, err := s.load()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, c)
}

// handlePut replaces custom_dns (whole config PUT from the UI form).
func (s *Server) handlePut(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CustomDNS string `json:"custom_dns"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	c, err := s.load()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	c.CustomDNS = body.CustomDNS
	if err := c.Save(s.ConfigPath); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if s.OnSaved != nil {
		s.OnSaved(c)
	}
	writeJSON(w, 200, c)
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
	if rule.Value == "" {
		writeJSON(w, 400, map[string]string{"error": "value required"})
		return
	}
	rule.Enabled = true
	c, err := s.load()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	c.Rules = append(c.Rules, rule)
	if err := c.Save(s.ConfigPath); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if s.OnSaved != nil {
		s.OnSaved(c)
	}
	writeJSON(w, 200, c)
}

func (s *Server) handleDelRule(w http.ResponseWriter, r *http.Request) {
	i, err := strconv.Atoi(r.PathValue("i"))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad index"})
		return
	}
	c, err := s.load()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if i < 0 || i >= len(c.Rules) {
		writeJSON(w, 404, map[string]string{"error": "no such rule"})
		return
	}
	c.Rules = append(c.Rules[:i], c.Rules[i+1:]...)
	if err := c.Save(s.ConfigPath); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if s.OnSaved != nil {
		s.OnSaved(c)
	}
	writeJSON(w, 200, c)
}
