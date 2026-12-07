// Command dnsrouter-app is the desktop shell. The DNS engine runs in the
// background service; this window is only its control panel.
package main

import (
	"net/http"
	"runtime"
	"time"
)

const uiURL = "http://127.0.0.1:8377/"

func main() {
	// GTK and WebView2 both expect their window on one fixed OS thread.
	runtime.LockOSThread()
	// Give the service a moment to come up after login or install instead of
	// navigating to a dead port; if it never answers, offer a native retry.
	for !waitForUI(uiURL, 10*time.Second) {
		if !retryDialog() {
			return
		}
	}
	runWindow(uiURL)
}

// waitForUI polls the panel until it answers 200 or the timeout passes.
func waitForUI(url string, timeout time.Duration) bool {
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
