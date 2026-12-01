//go:build windows

package attrib

import (
	"net"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

type winResolver struct{}

func newResolver() Resolver { return winResolver{} }

// ProcessName maps a UDP source port → owning PID (GetExtendedUdpTable) → image name.
func (winResolver) ProcessName(src net.Addr) string {
	ua, ok := src.(*net.UDPAddr)
	if !ok || ua.Port == 0 {
		return ""
	}
	pid := pidForPort(ua.Port)
	if pid == 0 {
		return ""
	}
	return processName(pid)
}

var (
	iphlpapi        = windows.NewLazySystemDLL("iphlpapi.dll")
	getExtendedUdpT = iphlpapi.NewProc("GetExtendedUdpTable")
)

const udpTableOwnerPID = 0 // UDP_TABLE_OWNER_PID

// mibUDPROwOwner_PID matches MIB_UDPROW_OWNER_PID (iphlpapi.h).
type mibUDPROwOwnerPID struct {
	LocalAddr uint32
	LocalPort uint32
	OwningPID uint32
}

// pidForPort returns the PID owning the given UDP port (0 if not found).
// It checks IPv4 then IPv6 tables. Port arrives in host order; the table
// stores it network-order.
func pidForPort(port int) uint32 {
	// Table stores dwLocalPort network-order in the low 16 bits (ntohs-able),
	// but some builds read back host order — compare both to stay correct.
	wantNTOH := uint32(port&0xFF)<<8 | uint32(port>>8)&0xFF
	wantRaw := uint32(port)
	for _, af := range []uint32{windows.AF_INET, windows.AF_INET6} {
		if pid := lookupTable(af, wantNTOH, wantRaw); pid != 0 {
			return pid
		}
	}
	return 0
}

func lookupTable(af, wantNetOrder, wantRaw uint32) uint32 {
	var size uint32
	// First call: query required size (ERROR_INSUFFICIENT_BUFFER = 122).
	r, _, _ := getExtendedUdpT.Call(0, uintptr(unsafe.Pointer(&size)), 0,
		uintptr(af), uintptr(udpTableOwnerPID), 0)
	if r != 0 && size == 0 {
		return 0
	}
	buf := make([]byte, size+64)
	r, _, _ = getExtendedUdpT.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0,
		uintptr(af), uintptr(udpTableOwnerPID), 0)
	if r != 0 {
		return 0
	}
	if size < 4 {
		return 0
	}
	n := *(*uint32)(unsafe.Pointer(&buf[0]))
	rowSize := uint32(unsafe.Sizeof(mibUDPROwOwnerPID{}))
	for i := uint32(0); i < n; i++ {
		off := 4 + i*rowSize // DWORD count + rows
		if off+rowSize > size {
			break
		}
		row := (*mibUDPROwOwnerPID)(unsafe.Pointer(&buf[off]))
		lp := row.LocalPort & 0xFFFF
		if (lp == wantNetOrder || lp == wantRaw) && row.OwningPID != 0 {
			return row.OwningPID
		}
	}
	return 0
}

var (
	nameMu    sync.Mutex
	nameCache = map[uint32]string{}
)

// processName resolves PID → executable base name without ".exe" (cached).
func processName(pid uint32) string {
	nameMu.Lock()
	defer nameMu.Unlock()
	if n, ok := nameCache[pid]; ok {
		return n
	}
	if len(nameCache) > 4096 {
		// PID reuse makes stale entries wrong anyway; cheap full reset.
		nameCache = map[uint32]string{}
	}

	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)

	var buf [windows.MAX_PATH]uint16
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return ""
	}
	base := filepath.Base(windows.UTF16ToString(buf[:size]))
	base = strings.TrimSuffix(base, ".exe")

	nameCache[pid] = base
	return base
}

// listProcesses enumerates running processes via a Toolhelp32 snapshot,
// returning image base names without ".exe".
func listProcesses() []string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	var out []string
	for err := windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		name := windows.UTF16ToString(pe.ExeFile[:])
		if i := strings.LastIndexAny(name, `/\`); i >= 0 {
			name = name[i+1:]
		}
		if len(name) > 4 && strings.EqualFold(name[len(name)-4:], ".exe") {
			name = name[:len(name)-4]
		}
		out = append(out, name)
	}
	return out
}
