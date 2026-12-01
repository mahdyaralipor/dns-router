package web

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"dnsrouter/internal/dnsusage"
)

// usageWindow tracks the DNS service's totals at the last power-on. When the
// power goes off the window closes and its totals are kept in last* for
// display, so "how much was used until disconnect" survives the switch going
// off.
type usageWindow struct {
	mu                   sync.Mutex
	base, baseRX         int64
	baseTX               int64
	since                time.Time
	active               bool
	lastBytes            int64
	lastRX, lastTX       int64
	lastBase, lastBaseRX int64
	lastBaseTX           int64
	lastSince            time.Time
	lastUntil            time.Time
	graceUntil           time.Time
	haveLast             bool
}

// lastGrace lets a closed window follow the panel for a while: panels publish
// usage in batches (about every 15 min here), so the reading at disconnect is
// often stale.
const lastGrace = 30 * time.Minute

// MarkConnected starts a fresh usage window from the current service total.
// Called on startup (when the DNS is already on) and after power-on.
func (s *Server) MarkConnected() {
	if s.UsageFn == nil {
		return
	}
	u, err := s.UsageFn()
	if err != nil {
		return // the next successful fetch seeds the baseline instead
	}
	w := &s.usage
	w.mu.Lock()
	w.base, w.baseRX, w.baseTX = u.UsedBytes, u.RXBytes, u.TXBytes
	w.since, w.active = time.Now(), true
	w.graceUntil = time.Time{} // a running session must not grow the closed one
	w.mu.Unlock()
}

// DisconnectUsage closes the window and keeps its totals. The service's totals
// at this moment are the closest reading to the switch going off.
func (s *Server) DisconnectUsage() {
	w := &s.usage
	w.mu.Lock()
	active, base, baseRX, baseTX, since := w.active, w.base, w.baseRX, w.baseTX, w.since
	w.active = false
	w.mu.Unlock()
	if !active || s.UsageFn == nil {
		return
	}
	u, err := s.UsageFn()
	if err != nil || u.UsedBytes < base {
		return
	}
	w.mu.Lock()
	w.lastBase, w.lastBaseRX, w.lastBaseTX = base, baseRX, baseTX
	w.lastBytes = u.UsedBytes - base
	w.lastRX, w.lastTX = max(0, u.RXBytes-baseRX), max(0, u.TXBytes-baseTX)
	w.lastSince, w.lastUntil, w.haveLast = since, time.Now(), true
	w.graceUntil = time.Now().Add(lastGrace)
	w.mu.Unlock()
}

// handleDNSUsage returns the DNS service's traffic usage for the current period.
func (s *Server) handleDNSUsage(w http.ResponseWriter, r *http.Request) {
	if s.UsageFn == nil {
		writeJSON(w, 200, map[string]any{"ok": false, "reason": "unconfigured"})
		return
	}
	u, err := s.UsageFn()
	if err != nil {
		reason := "fetch_failed"
		if errors.Is(err, dnsusage.ErrNoToken) {
			reason = "no_token"
		}
		if errors.Is(err, dnsusage.ErrNoEndpoint) {
			reason = "unconfigured"
		}
		writeJSON(w, 200, map[string]any{"ok": false, "reason": reason, "error": err.Error()})
		return
	}
	// Only count while the DNS is on. The first fetch after power-on seeds the
	// baseline, so a failed MarkConnected fetch costs only the gap until here.
	paused := false
	if c, err := s.load(); err == nil {
		paused = c.Paused
	}
	win := &s.usage
	win.mu.Lock()
	if !paused {
		if !win.active || u.UsedBytes < win.base {
			win.base, win.baseRX, win.baseTX = u.UsedBytes, u.RXBytes, u.TXBytes
			win.since, win.active = time.Now(), true
			win.graceUntil = time.Time{}
		}
		u.SinceBytes = u.UsedBytes - win.base
		u.SinceRXBytes = max(0, u.RXBytes-win.baseRX)
		u.SinceTXBytes = max(0, u.TXBytes-win.baseTX)
		at := win.since
		u.SinceAt = &at
	}
	if win.haveLast {
		// Keep the closed window current only until the panel's batch lands;
		// after that another device's usage must not inflate it.
		if paused && time.Now().Before(win.graceUntil) && u.UsedBytes >= win.lastBase {
			win.lastBytes = u.UsedBytes - win.lastBase
			win.lastRX = max(0, u.RXBytes-win.lastBaseRX)
			win.lastTX = max(0, u.TXBytes-win.lastBaseTX)
		}
		at, until := win.lastSince, win.lastUntil
		u.LastBytes, u.LastRXBytes, u.LastTXBytes = win.lastBytes, win.lastRX, win.lastTX
		u.LastSince, u.LastUntil = &at, &until
	}
	win.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true, "usage": u})
}
