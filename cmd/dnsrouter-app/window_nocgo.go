//go:build linux && !cgo

package main

import "log"

// The GTK/WebKitGTK window needs cgo; keep `go build ./...` compiling without
// it and fail with a useful message instead.
func runWindow(string) {
	log.Fatal("dnsrouter-app needs cgo: build with CGO_ENABLED=1")
}

func retryDialog() bool { return false }
