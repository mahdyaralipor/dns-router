//go:build linux

package attrib

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

type linuxResolver struct{}

func newResolver() Resolver { return linuxResolver{} }

func (linuxResolver) ProcessName(src net.Addr) string {
	udpAddr, ok := src.(*net.UDPAddr)
	if !ok {
		return ""
	}
	// Match on hex-encoded local port the way /proc/net/udp formats it.
	port := fmt.Sprintf("%04X", udpAddr.Port)
	inode := findInode(port)
	if inode == "" {
		return ""
	}
	return pidToName(inode)
}

// findInode scans /proc/net/udp{,6} for a socket with the given local port.
func findInode(port string) string {
	for _, path := range []string{"/proc/net/udp", "/proc/net/udp6"} {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		first := true
		for sc.Scan() {
			if first { // header
				first = false
				continue
			}
			fields := strings.Fields(sc.Text())
			if len(fields) < 10 {
				continue
			}
			// local_address = IP:PORT in hex; PORT is after the last ':'.
			la := fields[1]
			if i := strings.LastIndex(la, ":"); i >= 0 && la[i+1:] == port {
				f.Close()
				return fields[9] // inode
			}
		}
		f.Close()
	}
	return ""
}

// pidToName walks /proc/*/fd looking for socket:[inode], then reads comm.
func pidToName(inode string) string {
	want := "socket:[" + inode + "]"
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() || !isDigits(e.Name()) {
			continue
		}
		fdDir := filepath.Join("/proc", e.Name(), "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue // permission or exited
		}
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil {
				continue
			}
			if link == want {
				return comm(e.Name())
			}
		}
	}
	return ""
}

func comm(pid string) string {
	b, err := os.ReadFile(filepath.Join("/proc", pid, "comm"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(s) > 0
}

// listProcesses returns comm for every readable user process. Kernel threads
// and zombies have an empty cmdline and never send DNS queries, so skip them;
// the router itself is skipped too.
func listProcesses() []string {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() || !isDigits(e.Name()) {
			continue
		}
		cmd, err := os.ReadFile(filepath.Join("/proc", e.Name(), "cmdline"))
		if err != nil || len(cmd) == 0 {
			continue
		}
		n := comm(e.Name())
		if n == "" || n == "dnsrouter" {
			continue
		}
		out = append(out, n)
	}
	return out
}
