package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"dnsrouter/internal/config"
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

func TestIndexServed(t *testing.T) {
	s, _ := newTestServer(t)
	w, _ := do(t, s.Handler(), "GET", "/", nil)
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("DNS Router")) {
		t.Errorf("index = %d", w.Code)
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
