// Package dnsusage reads a DNS service's panel bandwidth API so the local UI
// can show how much traffic the service has consumed for this period.
package dnsusage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// ErrNoToken means no panel token has been put on this machine yet.
var ErrNoToken = errors.New("dnsusage: token not configured")

// ErrNoEndpoint means no panel URL is configured, so usage display is off.
var ErrNoEndpoint = errors.New("dnsusage: usage endpoint not configured")

// Usage is the part of the panel's bandwidth report the UI shows for this period.
type Usage struct {
	UsedBytes   int64     `json:"used_bytes"`
	RXBytes     int64     `json:"rx_bytes"`
	TXBytes     int64     `json:"tx_bytes"`
	LimitBytes  int64     `json:"limit_bytes"`
	Percent     int       `json:"percent"`
	Connections uint64    `json:"connections"`
	PeriodEnd   time.Time `json:"period_end"`
	FetchedAt   time.Time `json:"fetched_at"`
	// SinceBytes/SinceAt are filled locally: how much the account used from
	// the moment the DNS was switched on, and when that happened. Last* is the
	// previous, already-closed window so the two can be compared after a
	// disconnect/reconnect.
	SinceBytes   int64      `json:"since_bytes"`
	SinceRXBytes int64      `json:"since_rx_bytes"`
	SinceTXBytes int64      `json:"since_tx_bytes"`
	SinceAt      *time.Time `json:"since_at,omitempty"`
	LastBytes    int64      `json:"last_bytes"`
	LastRXBytes  int64      `json:"last_rx_bytes"`
	LastTXBytes  int64      `json:"last_tx_bytes"`
	LastSince    *time.Time `json:"last_since,omitempty"`
	LastUntil    *time.Time `json:"last_until,omitempty"`
}

type bandwidth struct {
	Monthly struct {
		TotalBytes  int64     `json:"total_bytes"`
		RXBytes     int64     `json:"rx_bytes"`
		TXBytes     int64     `json:"tx_bytes"`
		Connections uint64    `json:"connections"`
		PeriodEnd   time.Time `json:"period_end"`
	} `json:"monthly"`
	Limit struct {
		EffectiveBytes int64 `json:"effective_bytes"`
	} `json:"limit"`
	UsagePercent int `json:"usage_percent"`
}

// Fetch asks the panel at baseURL how much traffic this account used. token is
// sent as a Bearer token.
func Fetch(ctx context.Context, baseURL, token string) (*Usage, error) {
	url := strings.TrimRight(baseURL, "/") + "/api/user/bandwidth"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("dnsusage: HTTP %d", resp.StatusCode)
	}
	var b bandwidth
	if err := json.NewDecoder(resp.Body).Decode(&b); err != nil {
		return nil, err
	}
	if b.Limit.EffectiveBytes <= 0 {
		return nil, errors.New("dnsusage: response has no traffic limit")
	}
	return &Usage{
		UsedBytes:   b.Monthly.TotalBytes,
		RXBytes:     b.Monthly.RXBytes,
		TXBytes:     b.Monthly.TXBytes,
		LimitBytes:  b.Limit.EffectiveBytes,
		Percent:     b.UsagePercent,
		Connections: b.Monthly.Connections,
		PeriodEnd:   b.Monthly.PeriodEnd,
		FetchedAt:   time.Now(),
	}, nil
}
