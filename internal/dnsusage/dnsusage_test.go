package dnsusage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchParsesUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q, want Bearer test-token", got)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"monthly":{"connections":97950,"total_bytes":35961982798,"rx_bytes":32000000000,"tx_bytes":3961982798,"period_end":"2026-12-22T06:30:34.000Z"},
			"limit":{"effective_bytes":322122547200},
			"usage_percent":11
		}`))
	}))
	defer srv.Close()

	u, err := Fetch(context.Background(), srv.URL, "test-token")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if u.UsedBytes != 35961982798 || u.LimitBytes != 322122547200 {
		t.Errorf("bytes = %d/%d, want 35961982798/322122547200", u.UsedBytes, u.LimitBytes)
	}
	if u.RXBytes != 32000000000 || u.TXBytes != 3961982798 {
		t.Errorf("rx/tx = %d/%d, want 32000000000/3961982798", u.RXBytes, u.TXBytes)
	}
	if u.Percent != 11 || u.Connections != 97950 {
		t.Errorf("percent/connections = %d/%d, want 11/97950", u.Percent, u.Connections)
	}
	if u.PeriodEnd.Year() != 2026 || u.PeriodEnd.Month() != 12 {
		t.Errorf("period end = %v, want 2026-12", u.PeriodEnd)
	}
}

func TestFetchRejectsBadResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusUnauthorized)
	}))
	defer srv.Close()

	if _, err := Fetch(context.Background(), srv.URL, "bad"); err == nil {
		t.Fatal("Fetch with HTTP 401 returned nil error")
	}
}
