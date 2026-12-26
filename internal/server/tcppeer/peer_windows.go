package tcppeer

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

const (
	tcpTableOwnerPIDAll = 5
	stateEstablished    = 5
)

type tcpRowOwnerPID struct {
	State, LocalAddr, LocalPort, RemoteAddr, RemotePort, OwningPID uint32
}

// Connections lists the established IPv4 connections of this computer.
func Connections() ([]Connection, error) {
	size := uint32(0)
	_, _, _ = procGetExtendedTCPTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, tcpTableOwnerPIDAll, 0)
	for attempt := 0; attempt < 4; attempt++ {
		buffer := make([]byte, size+4096)
		size = uint32(len(buffer))
		status, _, _ := procGetExtendedTCPTable.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, tcpTableOwnerPIDAll, 0)
		if status == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
			continue
		}
		if status != 0 {
			return nil, windows.Errno(status)
		}
		var connections []Connection
		count := binary.LittleEndian.Uint32(buffer)
		rowSize := unsafe.Sizeof(tcpRowOwnerPID{})
		for index := uint32(0); index < count; index++ {
			offset := 4 + uintptr(index)*rowSize
			if offset+rowSize > uintptr(len(buffer)) {
				break
			}
			row := (*tcpRowOwnerPID)(unsafe.Pointer(&buffer[offset]))
			if row.State == stateEstablished {
				connections = append(connections, Connection{
					endpoint(row.LocalAddr, row.LocalPort), endpoint(row.RemoteAddr, row.RemotePort), Socket{PID: int(row.OwningPID)},
				})
			}
		}
		return connections, nil
	}
	return nil, fmt.Errorf("the TCP table keeps growing")
}

// endpoint converts an address and a port in network byte order; the port is in
// the low 16 bits.
func endpoint(address, port uint32) netip.AddrPort {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], address)
	return netip.AddrPortFrom(netip.AddrFrom4(raw), uint16(port>>8&0xff|port&0xff<<8))
}
