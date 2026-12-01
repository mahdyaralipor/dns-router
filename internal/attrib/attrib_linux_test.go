//go:build linux

package attrib

import (
	"net"
	"os"
	"strings"
	"testing"
)

// Real end-to-end: bind a UDP socket, "query" ourselves, attribute the source port.
func TestProcessNameSelf(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	port := pc.LocalAddr().(*net.UDPAddr).Port

	r := New()
	got := r.ProcessName(&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})

	// The socket belongs to this test process; comm is the test binary name.
	want, err := os.ReadFile("/proc/self/comm")
	if err != nil {
		t.Fatal(err)
	}
	wantName := strings.TrimSpace(string(want))
	if got != wantName {
		t.Errorf("ProcessName = %q, want %q (this test process)", got, wantName)
	}
}

func TestProcessNameUnknownPort(t *testing.T) {
	if got := New().ProcessName(&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1}); got != "" {
		t.Errorf("expected \"\" for closed port, got %q", got)
	}
}

func TestListProcesses(t *testing.T) {
	names := ListProcesses()
	if len(names) == 0 {
		t.Fatal("expected at least one running process")
	}
	// sorted case-insensitively + de-duplicated + no empty names
	for i, n := range names {
		if n == "" {
			t.Fatal("empty process name")
		}
		if i > 0 {
			a, b := strings.ToLower(names[i-1]), strings.ToLower(n)
			if a >= b {
				t.Fatalf("not sorted/unique: %q then %q", names[i-1], n)
			}
		}
	}
}
