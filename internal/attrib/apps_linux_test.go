//go:build linux

package attrib

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveLauncherWrapper(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "realdns")
	if err := os.WriteFile(target, []byte("\x7fELF\x02\x01\x01"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "launcher")
	body := "#!/bin/sh\nexec \"$(dirname \"$(readlink -f \"$0\")\")/realdns\" \"$@\"\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := resolveLauncher(script, 0); got != "realdns" {
		t.Fatalf("resolveLauncher = %q, want realdns", got)
	}
}

func TestResolveLauncherHereVar(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "chrome")
	if err := os.WriteFile(target, []byte("\x7fELF\x02\x01\x01"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "google-chrome")
	body := "#!/bin/bash\nHERE=\"$(dirname \"$(readlink -f \"$0\")\")\"\n" +
		"exec < /dev/null\nexec > >(exec cat)\nexec 2> >(exec cat >&2)\n" + // same preamble as Google's launcher
		"exec -a \"$0\" \"$HERE/chrome\" \"$@\"\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := resolveLauncher(script, 0); got != "chrome" {
		t.Fatalf("resolveLauncher = %q, want chrome", got)
	}
}

func TestIconLookup(t *testing.T) {
	dir := t.TempDir()
	png := filepath.Join(dir, "app.png")
	if err := os.WriteFile(png, []byte("\x89PNG\r\n\x1a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := iconFileIn("app", []string{dir}); got != png {
		t.Fatalf("iconFileIn = %q, want %q", got, png)
	}
	if got := iconFileIn("missing", []string{dir}); got != "" {
		t.Errorf("missing icon = %q, want empty", got)
	}
	// Absolute Icon= values (snap, /opt) are used in place, but only images.
	if got := iconFile(png); got != png {
		t.Errorf("absolute icon = %q, want %q", got, png)
	}
	xpm := filepath.Join(dir, "app.xpm")
	if err := os.WriteFile(xpm, []byte("xpm"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := iconFile(xpm); got != "" {
		t.Errorf("xpm icon should be rejected, got %q", got)
	}
}

func TestDesktopExec(t *testing.T) {
	cases := map[string]string{
		"/usr/bin/foo %U":                  "/usr/bin/foo",
		`"claude-desktop" %U`:              "claude-desktop",
		`env FOO=1 "/opt/Bar App/bar" --x`: "/opt/Bar App/bar",
		"/usr/share/code/code --unity %F":  "/usr/share/code/code",
	}
	for in, want := range cases {
		if got := desktopExec(in); got != want {
			t.Errorf("desktopExec(%q) = %q, want %q", in, got, want)
		}
	}
}
