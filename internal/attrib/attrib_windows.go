//go:build windows

package attrib

import "net"

// TODO(slice-3b): Windows — GetExtendedUdpTable → owning PID → process name.
// Until implemented, domain-only rules still work; app rules are skipped.
type winResolver struct{}

func newResolver() Resolver { return winResolver{} }

func (winResolver) ProcessName(net.Addr) string { return "" }
