// Package attrib maps a client source address to the owning process name.
package attrib

import "net"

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
