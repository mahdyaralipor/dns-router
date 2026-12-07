// Command dnsrouter-app is the desktop shell. The DNS engine runs in the
// background service; this window is only its native control panel.
package main

import (
	"net/http"
	"runtime"
	"time"
)

const apiBase = "http://127.0.0.1:8377"

func main() {
	// GTK and Win32 both expect their window on one fixed OS thread.
	runtime.LockOSThread()
	// Give the service a moment to come up after login or install instead of
	// opening a dead panel; if it never answers, offer a native retry.
	for !waitForService(apiBase+"/api/config", 10*time.Second) {
		if !retryDialog() {
			return
		}
	}
	runWindow(apiBase)
}

// waitForService polls the local API until it answers 200 or the timeout passes.
func waitForService(url string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: 500 * time.Millisecond}
	for {
		resp, err := client.Get(url)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return true
			}
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(200 * time.Millisecond)
	}
}
