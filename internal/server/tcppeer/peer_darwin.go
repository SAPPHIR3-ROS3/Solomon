package tcppeer

import (
	"encoding/binary"
	"net/netip"

	"golang.org/x/sys/unix"
)

// Records of net.inet.tcp.pcblist_n (xinpcb_n and xsocket_n of XNU), the list
// netstat reads. Each starts with its length and kind, aligned to 8 bytes.
const (
	recordSocket     = 0x001
	recordConnection = 0x010

	connectionRemotePort = 16
	connectionLocalPort  = 18
	connectionVersion    = 44
	connectionRemote     = 48
	connectionLocal      = 64
	connectionSize       = 80
	socketOwner          = 64
	socketProcess        = 68
	socketSize           = 72

	versionIPv4 = 0x1
)

// Connections lists the TCP connections of this computer.
func Connections() ([]Connection, error) {
	data, err := unix.SysctlRaw("net.inet.tcp.pcblist_n")
	if err != nil {
		return nil, err
	}
	var connections []Connection
	var current *Connection
	for offset := 0; offset+8 <= len(data); {
		length := int(binary.LittleEndian.Uint32(data[offset:]))
		if length < 8 || offset+length > len(data) {
			break
		}
		record := data[offset : offset+length]
		switch kind := binary.LittleEndian.Uint32(record[4:]); {
		case offset == 0: // the header of the list
		case kind == recordConnection && length >= connectionSize:
			current = &Connection{
				Local:  connectionAddress(record, connectionLocal, connectionLocalPort),
				Remote: connectionAddress(record, connectionRemote, connectionRemotePort),
			}
		case kind == recordSocket && length >= socketSize && current != nil:
			current.UID = binary.LittleEndian.Uint32(record[socketOwner:])
			current.PID = int(binary.LittleEndian.Uint32(record[socketProcess:]))
			connections = append(connections, *current)
			current = nil
		}
		offset += (length + 7) &^ 7
	}
	return connections, nil
}

func connectionAddress(record []byte, address, port int) netip.AddrPort {
	number := binary.BigEndian.Uint16(record[port:])
	if record[connectionVersion]&versionIPv4 != 0 {
		// An IPv4 address takes the last word.
		return netip.AddrPortFrom(netip.AddrFrom4([4]byte(record[address+12:address+16])), number)
	}
	return netip.AddrPortFrom(netip.AddrFrom16([16]byte(record[address:address+16])).Unmap(), number)
}
