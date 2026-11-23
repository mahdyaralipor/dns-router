//go:build !windows

package sysdns

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// All tests run against a temp "root" — the real system is never touched.
func makeRoot(t *testing.T, resolv string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "etc/resolv.conf"), []byte(resolv), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCaptureUpstreams(t *testing.T) {
	root := makeRoot(t, "nameserver 192.168.1.1\nnameserver 8.8.8.8\nsearch lan\n")
	got, err := CaptureUpstreams(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"192.168.1.1", "8.8.8.8"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCaptureNoNameserver(t *testing.T) {
	root := makeRoot(t, "search lan\n")
	if _, err := CaptureUpstreams(root); err == nil {
		t.Error("expected error when no nameservers")
	}
}

func TestApplyRestoreRoundTrip(t *testing.T) {
	orig := "nameserver 192.168.100.1\n"
	root := makeRoot(t, orig)

	// Apply → resolv.conf points at proxy, backup exists.
	if err := Apply(root, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, "etc/resolv.conf"))
	if !strings.Contains(string(b), "nameserver 127.0.0.1") {
		t.Errorf("apply did not point at proxy: %s", b)
	}
	if _, err := os.Stat(filepath.Join(root, "etc", backupName)); err != nil {
		t.Error("backup missing after apply")
	}

	// Re-apply must not clobber the original backup (idempotent).
	if err := Apply(root, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}

	// Restore → original content back, backup gone.
	if err := Restore(root); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(root, "etc/resolv.conf"))
	if string(b) != orig {
		t.Errorf("restore: got %q, want %q", b, orig)
	}
	if _, err := os.Stat(filepath.Join(root, "etc", backupName)); !os.IsNotExist(err) {
		t.Error("backup should be removed after restore")
	}
}

func TestRestoreNoopWhenNeverApplied(t *testing.T) {
	root := makeRoot(t, "nameserver 1.1.1.1\n")
	if err := Restore(root); err != nil {
		t.Errorf("restore without apply should be no-op, got %v", err)
	}
}
