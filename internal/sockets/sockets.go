// Package sockets resets an app's network after its DNS route changes, so the
// app resolves again instead of reusing the old path.
package sockets

import "strings"

// networkServiceMark is the flag Chromium/Electron puts on the process that
// owns its DNS cache and HTTP connections.
const networkServiceMark = "--utility-sub-type=network.mojom.NetworkService"

// norm matches the process-name normalization used by the rules package, so a
// rule saved as "Cursor.exe" matches the process name ss/Toolhelp report.
func norm(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	return strings.TrimSuffix(s, ".exe")
}
