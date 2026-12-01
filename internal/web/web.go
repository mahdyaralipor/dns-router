// Package web serves the local control UI (127.0.0.1 only) for editing rules.
package web

import (
	_ "embed"
	"encoding/json"
	"net"
	"net/http"
	"os"

	"dnsrouter/internal/config"
	"dnsrouter/internal/dnsusage"
)

//go:embed logo.svg
var logoSVG []byte

type Server struct {
	ConfigPath string
	// OnSaved is called after a successful save (e.g. to log).
	OnSaved func(*config.Config)
	// SetSystemDNS points the OS resolver at the local proxy (enabled) or puts
	// the original back (disabled). nil leaves the system untouched (tests).
	SetSystemDNS func(enabled bool) error
	// UsageFn reads the DNS service's traffic usage; nil means not configured.
	UsageFn func() (*dnsusage.Usage, error)

	usage usageWindow
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// The page is served from the binary: never let a browser keep a stale UI
		// after the service is upgraded.
		w.Header().Set("Cache-Control", "no-store")
		w.Write(indexHTML)
	})
	mux.HandleFunc("GET /logo.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		w.Write(logoSVG)
	})
	mux.HandleFunc("GET /api/config", s.handleGet)
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/dns-usage", s.handleDNSUsage)
	mux.HandleFunc("POST /api/config", s.handlePut)
	mux.HandleFunc("GET /api/apps", s.handleListApps)
	mux.HandleFunc("GET /api/icon/{name}", s.handleAppIcon)
	mux.HandleFunc("POST /api/rules", s.handleAddRule)
	mux.HandleFunc("POST /api/rules/{i}/toggle", s.handleToggleRule)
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
			return &config.Config{Mode: config.ModeWhitelist}, nil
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
