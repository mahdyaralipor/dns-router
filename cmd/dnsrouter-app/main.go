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
	runWindow(uiURL, waitForUI(uiURL, 8*time.Second))
}

// waitForUI gives the service a moment to come up, which matters right after
// login or install, instead of flashing a network error page.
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

// offlineHTML keeps the failure inside the app window and offers a retry.
func offlineHTML(url string) string {
	return `<!doctype html>
<html lang="fa" dir="rtl"><meta charset="utf-8">
<title>DNS Router</title>
<body style="margin:0;min-height:100vh;display:grid;place-items:center;background:#0A0B0D;color:#F4F2EC;font-family:'Vazirmatn','Segoe UI',Tahoma,sans-serif">
<div style="text-align:center;padding:32px">
<h1 style="font-size:22px;margin:0 0 10px">سرویس DNS Router در دسترس نیست</h1>
<p style="color:#8F939B;margin:0 0 22px">سرویس پس‌زمینه هنوز بالا نیامده است. یک لحظه بعد دوباره تلاش کن.</p>
<a href="` + url + `" style="display:inline-block;padding:10px 22px;border-radius:12px;background:#C6F432;color:#0A0B0D;text-decoration:none;font-weight:700">تلاش دوباره</a>
</div></body></html>`
}
