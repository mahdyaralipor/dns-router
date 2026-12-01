// Package attrib maps a client source address to the owning process name.
package attrib

import (
	"net"
	"sort"
	"strings"
	"sync"
	"time"
)

// Resolver is the interface the proxy consumes; platform files provide it.
type Resolver interface {
	// ProcessName returns the process name for a UDP source address
	// (e.g. "cursor"), or "" if it cannot be determined.
	ProcessName(src net.Addr) string
}

// New returns the platform-specific resolver.
func New() Resolver {
	return newResolver()
}

// InstalledApp is an application the picker can offer even when it is not
// running. Name is what a rule must store (process name); Label is the
// human title from the desktop entry. IconFile is the local image the HTTP
// layer serves; it is never serialized.
type InstalledApp struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	IconFile string `json:"-"`
}

var (
	installedMu    sync.Mutex
	installedAt    time.Time
	installedCache []InstalledApp
)

// ListInstalledApps returns installed applications, de-duplicated by process
// name and sorted by label. The result is cached briefly so the icon endpoint
// can resolve one entry per request without re-reading every desktop file.
func ListInstalledApps() []InstalledApp {
	installedMu.Lock()
	defer installedMu.Unlock()
	if time.Since(installedAt) < 5*time.Second {
		return append([]InstalledApp(nil), installedCache...)
	}
	seen := map[string]int{}
	out := []InstalledApp{}
	for _, a := range listInstalledApps() {
		key := strings.ToLower(a.Name)
		if key == "" {
			continue
		}
		if i, ok := seen[key]; ok {
			// Two launchers can share a process name (e.g. a browser and a
			// web-app shortcut). Keep the one with a real icon and title.
			if out[i].IconFile == "" && a.IconFile != "" {
				out[i] = a
			}
			continue
		}
		seen[key] = len(out)
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Label) < strings.ToLower(out[j].Label) })
	installedCache = out
	installedAt = time.Now()
	return append([]InstalledApp(nil), out...)
}

// ListProcesses returns the sorted, de-duplicated names of currently running
// processes (base name, no path, no ".exe"). Best-effort: processes that
// cannot be read are skipped.
func ListProcesses() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, n := range listProcesses() {
		key := strings.ToLower(n)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}
