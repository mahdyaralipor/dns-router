//go:build windows

package attrib

// listInstalledApps is not implemented on Windows: the picker lists running
// apps only. shortcut: add Start-Menu/registry scanning when Windows parity matters.
func listInstalledApps() []InstalledApp { return nil }
