//go:build windows

package sysdns

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// IsApplied reports whether Apply already ran (state file present), so a
// re-install won't re-capture the proxy address as the "default" upstream.
func IsApplied(root string) bool {
	_, err := os.Stat(stateFile(root))
	return err == nil
}

// stateFile records each adapter's original DNS so Restore can undo Apply.
// Written next to resolv.conf.dnsrouter.bak's spirit: %ProgramData%\dnsrouter.
func stateFile(root string) string {
	if pd := os.Getenv("ProgramData"); pd != "" {
		return filepath.Join(pd, "dnsrouter", "state.json")
	}
	return filepath.Join(root, "ProgramData", "dnsrouter", "state.json")
}

type dnsState struct {
	Adapters map[string][]string `json:"adapters"` // alias → original servers
}

// ps runs PowerShell and returns trimmed stdout.
func ps(script string) (string, error) {
	cmd := exec.Command("powershell", "-NoProfile", "-Command", script)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("powershell: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// CaptureUpstreams returns the unique DNS servers of active IPv4 adapters.
func CaptureUpstreams(root string) ([]string, error) {
	out, err := ps(`(Get-DnsClientServerAddress -AddressFamily IPv4 |
		Where-Object { $_.ServerAddresses.Count -gt 0 } |
		ForEach-Object { $_.ServerAddresses }) -join ','`)
	if err != nil {
		return nil, err
	}
	var seen []string
	for _, s := range strings.Split(out, ",") {
		s = strings.TrimSpace(s)
		if s != "" {
			seen = append(seen, s)
		}
	}
	if len(seen) == 0 {
		return nil, fmt.Errorf("no DNS servers found")
	}
	return seen, nil
}

// Apply saves each active adapter's DNS then points it at the local proxy.
// shortcut: applies to all active IPv4 adapters, single-homed machines only
// — upgrade to per-adapter selection when multi-homed setups matter.
func Apply(root, proxyAddr string) error {
	cur, err := ps(`(Get-DnsClientServerAddress -AddressFamily IPv4 |
		Where-Object { $_.InterfaceAlias -and $_.InterfaceAlias -ne '' } |
		ForEach-Object { $_.InterfaceAlias + '|' + ($_.ServerAddresses -join ';') }) -join '||'`)
	if err != nil {
		return err
	}

	st := dnsState{Adapters: map[string][]string{}}
	// Keep originals captured by the first Apply: reading them again now would
	// capture our own 127.0.0.1 and break Restore (DNS loop).
	if b, err := os.ReadFile(stateFile(root)); err == nil {
		if err := json.Unmarshal(b, &st); err != nil {
			return fmt.Errorf("read saved DNS state: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if st.Adapters == nil {
		st.Adapters = map[string][]string{}
	}

	type adapterDNS struct {
		alias   string
		servers []string
	}
	var adapters []adapterDNS
	for _, pair := range strings.Split(cur, "||") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		parts := strings.SplitN(pair, "|", 2)
		a := adapterDNS{alias: strings.TrimSpace(parts[0])}
		if len(parts) == 2 {
			for _, s := range strings.Split(parts[1], ";") {
				if s = strings.TrimSpace(s); s != "" {
					a.servers = append(a.servers, s)
				}
			}
		}
		if _, captured := st.Adapters[a.alias]; !captured {
			st.Adapters[a.alias] = a.servers
		}
		adapters = append(adapters, a)
	}

	// Persist originals before touching adapters: a failure midway must still
	// leave Restore enough information to put every adapter back.
	b, _ := json.MarshalIndent(st, "", "  ")
	f := stateFile(root)
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(f, b, 0o644); err != nil {
		return err
	}

	for _, a := range adapters {
		q := strings.ReplaceAll(a.alias, "'", "''")
		if _, err := ps(fmt.Sprintf("Set-DnsClientServerAddress -InterfaceAlias '%s' -ServerAddresses ('%s')", q, proxyAddr)); err != nil {
			return fmt.Errorf("set DNS on %q: %w", a.alias, err)
		}
	}
	return nil
}

// Restore puts every adapter's original servers back (no-op if never applied).
func Restore(root string) error {
	f := stateFile(root)
	b, err := os.ReadFile(f)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var st dnsState
	if err := json.Unmarshal(b, &st); err != nil {
		return err
	}
	var firstErr error
	for alias, servers := range st.Adapters {
		q := strings.ReplaceAll(alias, "'", "''")
		var err error
		if len(servers) == 0 {
			// Original was DHCP-assigned → clear static override.
			if _, err = ps(fmt.Sprintf("Set-DnsClientServerAddress -InterfaceAlias '%s' -ResetServerAddresses", q)); err != nil {
				err = fmt.Errorf("reset %q: %w", alias, err)
			}
		} else {
			quoted := make([]string, len(servers))
			for i, s := range servers {
				quoted[i] = "'" + strings.ReplaceAll(s, "'", "''") + "'"
			}
			if _, err = ps(fmt.Sprintf("Set-DnsClientServerAddress -InterfaceAlias '%s' -ServerAddresses (%s)", q, strings.Join(quoted, ","))); err != nil {
				err = fmt.Errorf("restore %q: %w", alias, err)
			}
		}
		// A removed adapter (e.g. a VPN) must not block restoring the rest.
		// Keep the state file on failure so a later uninstall can retry.
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil {
		return firstErr
	}
	return os.Remove(f)
}
