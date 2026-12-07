package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWaitForUI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	if !waitForUI(srv.URL, time.Second) {
		t.Fatal("a listening panel should count as ready")
	}
}

func TestWaitForUIRejectsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	if waitForUI(srv.URL, 300*time.Millisecond) {
		t.Fatal("a non-200 panel is not ready")
	}
}
