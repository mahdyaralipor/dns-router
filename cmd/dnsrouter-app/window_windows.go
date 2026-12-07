//go:build windows

package main

import (
	"os"
	"path/filepath"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

func init() {
	// Crisp text at 125%/150% scaling; WebView2 needs an aware host window.
	proc := windows.NewLazySystemDLL("user32.dll").NewProc("SetProcessDpiAwarenessContext")
	if proc.Find() == nil {
		const perMonitorV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
		proc.Call(perMonitorV2)
	}
}

func runWindow(url string) {
	// The default profile sits next to the exe, inside Program Files, which a
	// normal (non-admin) user cannot write. Keep it per-user instead.
	dataPath := ""
	if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
		dataPath = filepath.Join(dir, "dnsrouter", "webview2")
	}
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  dataPath,
		WindowOptions: webview2.WindowOptions{
			Title:  "DNS Router",
			Width:  1180,
			Height: 820,
			IconId: 1, // RT_GROUP_ICON from rsrc_windows_amd64.syso
			Center: true,
		},
	})
	if w == nil {
		messageBox("DNS Router", "Microsoft Edge WebView2 Runtime نصب نیست.\nآن را از سایت مایکروسافت نصب کن و برنامه را دوباره باز کن.")
		return
	}
	defer w.Destroy()
	w.Navigate(url)
	w.Run()
}

// retryDialog asks whether to wait for the service again, instead of showing
// a web error page inside the window.
func retryDialog() bool {
	const (
		mbRetryCancel = 0x05
		mbIconError   = 0x10
		idRetry       = 4
	)
	data := os.Getenv("ProgramData")
	if data == "" {
		data = `C:\ProgramData`
	}
	text := "سرویس DNS Router در دسترس نیست.\n" +
		"سرویس پس‌زمینه هنوز بالا نیامده است. دوباره تلاش کن؟\n\n" +
		"لاگ: " + filepath.Join(data, "dnsrouter", "dnsrouter.log")
	return msgBox("DNS Router", text, mbRetryCancel|mbIconError) == idRetry
}

func messageBox(title, text string) {
	msgBox(title, text, 0x10) // MB_ICONERROR
}

// msgBox is the only way to report failure: the exe is built with
// -H windowsgui and has no console.
func msgBox(title, text string, flags uintptr) uintptr {
	user32 := windows.NewLazySystemDLL("user32.dll")
	proc := user32.NewProc("MessageBoxW")
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	r, _, _ := proc.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), flags)
	return r
}
