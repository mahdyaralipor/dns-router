//go:build windows

package sockets

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi    = windows.NewLazySystemDLL("iphlpapi.dll")
	getTCPTable = iphlpapi.NewProc("GetExtendedTcpTable")
	setTCPEntry = iphlpapi.NewProc("SetTcpEntry")
	dnsapi      = windows.NewLazySystemDLL("dnsapi.dll")
	flushDNS    = dnsapi.NewProc("DnsFlushResolverCache")
)

const (
	tcpTableOwnerPIDAll = 5
	mibTCPStateEstab    = 5
	mibTCPStateDelete   = 12
)

// MIB_TCPROW_OWNER_PID (iphlpapi.h).
type mibTCPRowOwnerPID struct {
	State      uint32
	LocalAddr  uint32
	LocalPort  uint32
	RemoteAddr uint32
	RemotePort uint32
	OwningPID  uint32
}

// MIB_TCPROW (iphlpapi.h).
type mibTCPRow struct {
	State      uint32
	LocalAddr  uint32
	LocalPort  uint32
	RemoteAddr uint32
	RemotePort uint32
}

// CloseApp resets the app's network so the next connection follows the new
// route: it drops established IPv4 TCP connections and restarts the app's
// Chromium/Electron network service, whose DNS cache would otherwise reconnect
// to the old address. The app itself stays open.
func CloseApp(app string) (int, error) {
	app = norm(app)
	if app == "" {
		return 0, nil
	}
	pids := appPIDs(app)
	if len(pids) == 0 {
		return 0, nil
	}
	// SetTcpEntry only takes MIB_TCPROW (IPv4); Windows has no public IPv6
	// equivalent, so v6 connections keep their old path until the app restarts.
	closed, err := closeV4(pids)
	if n := restartNetworkService(pids); n > 0 {
		closed += n
	}
	// Flush even when no socket was closed: the app may only hold a cached
	// answer, and that cache is exactly what a route change must invalidate.
	if flushDNS.Find() == nil {
		flushDNS.Call()
	}
	return closed, err
}

// UNICODE_STRING (winternl.h).
type unicodeString struct {
	Length        uint16
	MaximumLength uint16
	Buffer        *uint16
}

// commandLine reads a process's command line, or "" when it is unavailable.
func commandLine(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]byte, 64*1024+64)
	var ret uint32
	err = windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation,
		unsafe.Pointer(&buf[0]), uint32(len(buf)), &ret)
	if err != nil {
		return ""
	}
	us := (*unicodeString)(unsafe.Pointer(&buf[0]))
	if us.Buffer == nil || us.Length == 0 {
		return ""
	}
	return windows.UTF16ToString(unsafe.Slice(us.Buffer, int(us.Length/2)))
}

// restartNetworkService terminates the app's Chromium/Electron network service;
// Chromium respawns it with an empty DNS cache. Returns how many were stopped.
func restartNetworkService(pids map[uint32]bool) int {
	var n int
	for pid := range pids {
		if !strings.Contains(commandLine(pid), networkServiceMark) {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
		if err != nil {
			continue
		}
		if windows.TerminateProcess(h, 1) == nil {
			n++
		}
		windows.CloseHandle(h)
	}
	return n
}

func closeV4(pids map[uint32]bool) (int, error) {
	var size uint32
	r, _, _ := getTCPTable.Call(0, uintptr(unsafe.Pointer(&size)), 0,
		uintptr(windows.AF_INET), tcpTableOwnerPIDAll, 0)
	if r != 0 && r != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
		return 0, fmt.Errorf("GetExtendedTcpTable size: %w", syscall.Errno(r))
	}
	if size == 0 {
		return 0, nil
	}
	buf := make([]byte, size)
	r, _, _ = getTCPTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0,
		uintptr(windows.AF_INET), tcpTableOwnerPIDAll, 0)
	if r != 0 {
		return 0, fmt.Errorf("GetExtendedTcpTable: %w", syscall.Errno(r))
	}

	count := *(*uint32)(unsafe.Pointer(&buf[0]))
	rowSize := unsafe.Sizeof(mibTCPRowOwnerPID{})
	var closed int
	var firstErr error
	for i := uint32(0); i < count; i++ {
		off := uintptr(4) + uintptr(i)*rowSize // DWORD count + rows
		if off+rowSize > uintptr(len(buf)) {
			break
		}
		row := (*mibTCPRowOwnerPID)(unsafe.Pointer(&buf[off]))
		if row.State != mibTCPStateEstab || !pids[row.OwningPID] {
			continue
		}
		del := mibTCPRow{
			State:      mibTCPStateDelete,
			LocalAddr:  row.LocalAddr,
			LocalPort:  row.LocalPort,
			RemoteAddr: row.RemoteAddr,
			RemotePort: row.RemotePort,
		}
		r, _, _ := setTCPEntry.Call(uintptr(unsafe.Pointer(&del)))
		if r != 0 {
			if firstErr == nil {
				firstErr = fmt.Errorf("SetTcpEntry: %w", syscall.Errno(r))
			}
			continue
		}
		closed++
	}
	return closed, firstErr
}

// appPIDs returns the PIDs whose image name matches app.
func appPIDs(app string) map[uint32]bool {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	pids := map[uint32]bool{}
	for err := windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if norm(windows.UTF16ToString(pe.ExeFile[:])) == app {
			pids[pe.ProcessID] = true
		}
	}
	return pids
}
