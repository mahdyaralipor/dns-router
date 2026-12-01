//go:build linux

package attrib

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// listInstalledApps reads XDG .desktop entries and resolves each launcher to
// the process name the router matches (executable basename, comm's 15-byte cap).
// Launchers that exec a wrapper script are followed one or two levels so a
// rule saved as "chrome" really matches Chrome's process.
func listInstalledApps() []InstalledApp {
	var out []InstalledApp
	for _, dir := range desktopDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".desktop") {
				continue
			}
			if app, ok := parseDesktop(filepath.Join(dir, e.Name())); ok {
				out = append(out, app)
			}
		}
	}
	return out
}

func desktopDirs() []string {
	var dirs []string
	if h := os.Getenv("XDG_DATA_HOME"); h != "" {
		dirs = append(dirs, filepath.Join(h, "applications"))
	} else if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".local", "share", "applications"))
	}
	dataDirs := os.Getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	for _, d := range strings.Split(dataDirs, ":") {
		if d != "" {
			dirs = append(dirs, filepath.Join(d, "applications"))
		}
	}
	// The router runs as a root service, so the desktop user's launchers are
	// outside root's XDG dirs. System entries stay first so their labels win
	// de-duplication; these dirs only add what root would not otherwise see.
	if os.Geteuid() == 0 {
		dirs = append(dirs, "/var/lib/flatpak/exports/share/applications", "/var/lib/snapd/desktop/applications")
		if homes, err := filepath.Glob("/home/*/.local/share/applications"); err == nil {
			dirs = append(dirs, homes...)
		}
		if flats, err := filepath.Glob("/home/*/.local/share/flatpak/exports/share/applications"); err == nil {
			dirs = append(dirs, flats...)
		}
	}
	return dirs
}

func parseDesktop(path string) (InstalledApp, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return InstalledApp{}, false
	}
	section := ""
	vals := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = line
			continue
		}
		if section != "[Desktop Entry]" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if ok {
			if _, exists := vals[k]; !exists {
				vals[k] = v
			}
		}
	}
	if vals["Type"] != "Application" ||
		strings.EqualFold(vals["NoDisplay"], "true") ||
		strings.EqualFold(vals["Hidden"], "true") {
		return InstalledApp{}, false
	}
	exe, err := lookExecutable(desktopExec(vals["Exec"]))
	if err != nil {
		return InstalledApp{}, false
	}
	name := truncateComm(resolveLauncher(exe, 0))
	// A rule on an interpreter (python3.14, node, sh) would catch every script
	// the user runs, so those launchers are not offered as apps.
	if name == "" || isInterpreter(name) {
		return InstalledApp{}, false
	}
	label := vals["Name[fa_IR]"]
	if label == "" {
		label = vals["Name[fa]"]
	}
	if label == "" {
		label = vals["Name"]
	}
	if label == "" {
		label = name
	}
	return InstalledApp{Name: name, Label: label, IconFile: iconFile(vals["Icon"])}, true
}

var fieldCode = regexp.MustCompile(`%[fFuUick]`)

var interpreterNames = map[string]bool{
	"sh": true, "bash": true, "dash": true, "zsh": true, "fish": true,
	"python": true, "python2": true, "python3": true,
	"node": true, "java": true, "perl": true, "ruby": true,
}

func isInterpreter(name string) bool {
	if interpreterNames[name] {
		return true
	}
	for _, p := range []string{"python", "node", "java", "perl", "ruby"} {
		if strings.HasPrefix(name, p) && len(name) > len(p) &&
			(name[len(p)] == '.' || (name[len(p)] >= '0' && name[len(p)] <= '9')) {
			return true
		}
	}
	return false
}

// desktopExec returns the executable token of an Exec line, skipping field
// codes and an "env VAR=value" prefix.
func desktopExec(s string) string {
	s = strings.TrimSpace(fieldCode.ReplaceAllString(s, ""))
	if strings.HasPrefix(s, "env ") {
		s = strings.TrimSpace(s[len("env "):])
		for strings.Contains(s, "=") {
			tok, rest := splitToken(s)
			if !strings.Contains(tok, "=") {
				break
			}
			s = strings.TrimSpace(rest)
		}
	}
	tok, _ := splitToken(s)
	return tok
}

// splitToken takes one whitespace-separated token off s, honoring quotes.
func splitToken(s string) (tok, rest string) {
	s = strings.TrimLeft(s, " \t")
	if s == "" {
		return "", ""
	}
	if s[0] == '"' || s[0] == '\'' {
		if i := strings.IndexByte(s[1:], s[0]); i >= 0 {
			return s[1 : 1+i], s[2+i:]
		}
	}
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i], s[i:]
	}
	return s, ""
}

func lookExecutable(tok string) (string, error) {
	if strings.ContainsRune(tok, '/') {
		return tok, nil
	}
	return exec.LookPath(tok)
}

// resolveLauncher maps an executable path to the name its process will have:
// ELF binaries keep their basename; shell wrappers are followed (HERE/ or
// dirname-style sibling execs) up to two levels.
func resolveLauncher(path string, depth int) string {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		real = path
	}
	if depth < 3 {
		f, err := os.Open(real)
		if err == nil {
			head := make([]byte, 4)
			n, _ := f.Read(head)
			f.Close()
			if n == 4 && string(head) == "\x7fELF" {
				return filepath.Base(real)
			}
			if b, err := os.ReadFile(real); err == nil && len(b) < 1<<20 &&
				strings.HasPrefix(string(b), "#!") {
				if target := scriptExecTarget(string(b), filepath.Dir(real)); target != "" {
					if p, err := lookExecutable(target); err == nil {
						if _, err := os.Stat(p); err == nil {
							return resolveLauncher(p, depth+1)
						}
					}
				}
			}
		}
	}
	return filepath.Base(real)
}

// scriptExecTarget returns the first binary a wrapper script execs.
func scriptExecTarget(script, here string) string {
	for _, line := range strings.Split(script, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "exec ") && !strings.HasPrefix(line, "exec\t") {
			continue
		}
		rest := strings.TrimSpace(line[len("exec"):])
		if strings.HasPrefix(rest, "-a ") {
			_, rest = splitToken(strings.TrimSpace(rest[len("-a"):]))
			rest = strings.TrimSpace(rest)
		}
		for _, prefix := range []string{"$HERE/", "${HERE}/"} {
			if i := strings.Index(rest, prefix); i >= 0 {
				return filepath.Join(here, tokenAfter(rest, i+len(prefix)))
			}
		}
		if strings.Contains(rest, "dirname") {
			if i := strings.LastIndex(rest, ")/"); i >= 0 {
				return filepath.Join(here, tokenAfter(rest, i+2))
			}
		}
		// Chrome's wrapper opens with fd juggling (`exec < /dev/null`,
		// `exec 2> >(exec cat)`); a redirect token names no binary.
		if tok, _ := splitToken(rest); tok != "" && !strings.ContainsAny(tok, "<>") {
			return tok
		}
	}
	return ""
}

func tokenAfter(s string, i int) string {
	s = strings.TrimLeft(s[i:], `"'`)
	if j := strings.IndexAny(s, "\"' \t"); j >= 0 {
		s = s[:j]
	}
	return s
}

// truncateComm mirrors TASK_COMM_LEN: the kernel keeps 15 bytes of the name.
func truncateComm(n string) string {
	if len(n) > 15 {
		return n[:15]
	}
	return n
}

// Icon search order prefers a crisp 64px asset from the common themes, then
// pixmaps (often one oversized PNG) as the last resort. Absolute Icon= values
// (snap and /opt installs) are used directly.
var iconDirs = buildIconDirs()

func buildIconDirs() []string {
	roots := []string{"/usr/share/icons", "/usr/local/share/icons", "/var/lib/flatpak/exports/share/icons"}
	if os.Geteuid() == 0 {
		if homes, err := filepath.Glob("/home/*/.local/share/flatpak/exports/share/icons"); err == nil {
			roots = append(roots, homes...)
		}
	}
	themes := []string{"hicolor", "Yaru", "Papirus", "Adwaita"}
	sizes := []string{"64x64", "48x48", "128x128", "256x256", "scalable", "32x32"}
	dirs := []string{}
	for _, root := range roots {
		for _, theme := range themes {
			for _, size := range sizes {
				dirs = append(dirs, filepath.Join(root, theme, size, "apps"))
			}
		}
	}
	return append(dirs, "/usr/share/pixmaps", "/usr/local/share/pixmaps")
}

func iconFile(icon string) string {
	icon = strings.TrimSpace(icon)
	if icon == "" {
		return ""
	}
	if filepath.IsAbs(icon) {
		return usableIcon(icon)
	}
	return iconFileIn(icon, iconDirs)
}

func iconFileIn(icon string, dirs []string) string {
	for _, dir := range dirs {
		for _, candidate := range []string{icon, icon + ".svg", icon + ".png"} {
			if p := usableIcon(filepath.Join(dir, candidate)); p != "" {
				return p
			}
		}
	}
	return ""
}

// usableIcon rejects anything a browser cannot render and caps the size.
func usableIcon(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".svg", ".jpg", ".jpeg", ".webp":
	default:
		return ""
	}
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return ""
	}
	return path
}
