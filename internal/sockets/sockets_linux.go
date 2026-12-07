//go:build linux

package sockets

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

// ssProc matches the process list ss prints for a socket:
// users:(("cursor",pid=123,fd=4),("cursor",pid=124,fd=9))
var ssProc = regexp.MustCompile(`\("([^"]*)",pid=\d+`)

// CloseApp resets the app's network so the next connection follows the new
// route. Besides closing live sockets, it restarts the app's Chromium/Electron
// network service, whose DNS cache would otherwise reconnect to the old
// address. The app itself stays open.
func CloseApp(app string) (int, error) {
	app = norm(app)
	if app == "" {
		return 0, nil
	}
	closed, err := closeSockets(app)
	if n := restartNetworkService(app); n > 0 {
		closed += n
	}
	return closed, err
}

// closeSockets destroys the established TCP and connected UDP sockets owned
// by processes named app. It uses ss from iproute2; the service runs as root,
// which SOCK_DESTROY requires.
func closeSockets(app string) (int, error) {
	ss, err := exec.LookPath("ss")
	if err != nil {
		return 0, fmt.Errorf("ss (iproute2) not found: %w", err)
	}

	var closed int
	var firstErr error
	for _, proto := range []string{"tcp", "udp"} {
		out, err := exec.Command(ss, "-H", "-n", "-p", "-"+proto[:1], "state", "established").Output()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, line := range strings.Split(string(out), "\n") {
			c, ok := parseSS(line)
			if !ok || !c.ownedBy(app) {
				continue
			}
			if err := c.kill(ss, proto); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			closed++
		}
	}
	return closed, firstErr
}

type ssConn struct {
	localPort string
	peerHost  string
	peerPort  string
	procs     []string
}

// parseSS reads one line of `ss -H -n -p` output.
func parseSS(line string) (ssConn, bool) {
	f := strings.Fields(line)
	if len(f) < 4 {
		return ssConn{}, false
	}
	_, lport, err := net.SplitHostPort(f[2])
	if err != nil {
		return ssConn{}, false
	}
	host, rport, err := net.SplitHostPort(f[3])
	if err != nil {
		return ssConn{}, false
	}
	if !isPort(lport) || !isPort(rport) {
		return ssConn{}, false
	}
	var c ssConn
	c.localPort, c.peerHost, c.peerPort = lport, host, rport
	for _, m := range ssProc.FindAllStringSubmatch(strings.Join(f[4:], " "), -1) {
		c.procs = append(c.procs, m[1])
	}
	return c, true
}

func isPort(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n > 0 && n <= 65535
}

func (c ssConn) ownedBy(app string) bool {
	for _, p := range c.procs {
		if norm(p) == app {
			return true
		}
	}
	return false
}

// kill destroys exactly one connection. The local port pins the socket; the
// peer address narrows it further where the filter syntax is unambiguous.
func (c ssConn) kill(ss, proto string) error {
	args := []string{"-K", "-n", "-" + proto[:1], "state", "established",
		"sport = :" + c.localPort, "dport = :" + c.peerPort}
	if strings.Count(c.peerHost, ":") == 0 {
		args = append(args, "dst = "+c.peerHost)
	}
	out, err := exec.Command(ss, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ss -K %s %s:%s: %v: %s", proto, c.peerHost, c.peerPort, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// isNetworkService reports whether a /proc entry belongs to app's
// Chromium/Electron network service.
func isNetworkService(app, comm string, cmdline []byte) bool {
	return norm(comm) == norm(app) && bytes.Contains(cmdline, []byte(networkServiceMark))
}

// restartNetworkService terminates the app's Chromium/Electron network service;
// Chromium respawns it with an empty DNS cache. Returns how many were stopped.
func restartNetworkService(app string) int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	var n int
	for _, e := range entries {
		if !e.IsDir() || !digits(e.Name()) {
			continue
		}
		dir := filepath.Join("/proc", e.Name())
		comm, err := os.ReadFile(filepath.Join(dir, "comm"))
		if err != nil {
			continue
		}
		cmdline, err := os.ReadFile(filepath.Join(dir, "cmdline"))
		if err != nil || !isNetworkService(app, string(comm), cmdline) {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if syscall.Kill(pid, syscall.SIGTERM) == nil {
			n++
		}
	}
	return n
}

func digits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}
