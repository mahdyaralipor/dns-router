//go:build linux

package sockets

import "testing"

func TestParseSS(t *testing.T) {
	c, ok := parseSS(`0      0       10.255.0.1:44062      1.1.1.1:443  users:(("cursor",pid=1864282,fd=3),("cursor",pid=1,fd=4))`)
	if !ok {
		t.Fatal("line not parsed")
	}
	if c.localPort != "44062" || c.peerHost != "1.1.1.1" || c.peerPort != "443" {
		t.Errorf("conn = %+v", c)
	}
	if !c.ownedBy("cursor") {
		t.Error("cursor should own the socket")
	}
	if c.ownedBy("chrome") {
		t.Error("chrome should not own the socket")
	}
}

func TestParseSSIPv6(t *testing.T) {
	c, ok := parseSS(`0      0       [::1]:44062      [2606:4700::1111]:443  users:(("Cursor.exe",pid=7,fd=3))`)
	if !ok {
		t.Fatal("line not parsed")
	}
	if c.peerHost != "2606:4700::1111" || c.peerPort != "443" {
		t.Errorf("conn = %+v", c)
	}
	if !c.ownedBy("cursor") {
		t.Error("Cursor.exe should normalize to cursor")
	}
}

func TestParseSSSkipsUnconnected(t *testing.T) {
	if _, ok := parseSS(`0      0       0.0.0.0:5353      *:*  users:(("avahi",pid=7,fd=3))`); ok {
		t.Error("wildcard peer should be skipped")
	}
}

func TestIsNetworkService(t *testing.T) {
	cmd := []byte("/usr/share/cursor/grokbuild\x00--type=utility\x00--utility-sub-type=network.mojom.NetworkService\x00")
	if !isNetworkService("grokbuild", "grokbuild\n", cmd) {
		t.Error("network service should match its app")
	}
	if !isNetworkService("Cursor.exe", "cursor\n", cmd) {
		t.Error("rule name should normalize like the process name")
	}
	if isNetworkService("chrome", "grokbuild\n", cmd) {
		t.Error("another app must not match")
	}
	if isNetworkService("grokbuild", "grokbuild\n", []byte("/usr/share/cursor/grokbuild\x00--type=renderer\x00")) {
		t.Error("renderer is not the network service")
	}
}
