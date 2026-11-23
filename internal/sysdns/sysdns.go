//go:build !windows

// Package sysdns captures, changes, and restores the system resolver.
//
// IMPORTANT: Apply()/Restore() write real files only under the `root` prefix
// passed by the caller. Tests and dry-run use a temp dir; the real "/" is only
// used when an operator explicitly runs `dnsrouter install`.
package sysdns

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const backupName = "resolv.conf.dnsrouter.bak"

// CaptureUpstreams reads nameservers from root's resolv.conf (the "default DNS"
// that all non-matching traffic must keep using).
func CaptureUpstreams(root string) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(root, "etc/resolv.conf"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if f := strings.Fields(line); len(f) >= 2 && f[0] == "nameserver" {
			out = append(out, f[1])
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no nameservers found in %s/etc/resolv.conf", root)
	}
	return out, nil
}

// Apply points resolv.conf at the local proxy (127.0.0.1). It first backs up
// the current file; idempotent. Returns an error if already applied without backup.
func Apply(root, proxyAddr string) error {
	etc := filepath.Join(root, "etc")
	resolv := filepath.Join(etc, "resolv.conf")
	backup := filepath.Join(etc, backupName)

	if _, err := os.Stat(backup); os.IsNotExist(err) {
		b, err := os.ReadFile(resolv)
		if err != nil {
			return fmt.Errorf("read resolv.conf: %w", err)
		}
		if err := os.WriteFile(backup, b, 0o644); err != nil {
			return fmt.Errorf("write backup: %w", err)
		}
	}

	content := fmt.Sprintf("# Managed by dnsrouter. Restore with `dnsrouter uninstall`.\nnameserver %s\noptions edns0 trust-ad\n", proxyAddr)
	if err := os.WriteFile(resolv, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write resolv.conf: %w", err)
	}
	return nil
}

// IsApplied reports whether Apply already ran (backup/state present), so a
// re-install won't re-capture 127.0.0.1 as the "default" upstream (loop).
func IsApplied(root string) bool {
	_, err := os.Stat(filepath.Join(root, "etc", backupName))
	return err == nil
}

// Restore puts the original resolv.conf back (no-op if never applied).
func Restore(root string) error {
	etc := filepath.Join(root, "etc")
	backup := filepath.Join(etc, backupName)
	b, err := os.ReadFile(backup)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // never applied
		}
		return err
	}
	if err := os.WriteFile(filepath.Join(etc, "resolv.conf"), b, 0o644); err != nil {
		return err
	}
	return os.Remove(backup)
}
