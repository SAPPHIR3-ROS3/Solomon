package tcppeer

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

// Connections lists the established TCP connections of this computer.
func Connections() ([]Connection, error) {
	var connections []Connection
	for _, path := range []string{"/proc/self/net/tcp", "/proc/self/net/tcp6"} {
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for line := range strings.Lines(string(data)) {
			fields := strings.Fields(line)
			// A closed socket has no owner any more and shows user 0.
			if len(fields) < 10 || fields[3] != "01" {
				continue
			}
			local, err := parseTCPAddress(fields[1])
			if err != nil {
				return nil, err
			}
			remote, err := parseTCPAddress(fields[2])
			if err != nil {
				return nil, err
			}
			owner, err := strconv.ParseUint(fields[7], 10, 32)
			if err != nil {
				return nil, err
			}
			inode, err := strconv.ParseUint(fields[9], 10, 64)
			if err != nil {
				return nil, err
			}
			connections = append(connections, Connection{local, remote, Socket{UID: uint32(owner), Inode: inode}})
		}
	}
	return connections, nil
}

// parseTCPAddress reads ADDRESS:PORT of /proc/net/tcp: 32-bit words in the byte
// order of the machine.
func parseTCPAddress(value string) (netip.AddrPort, error) {
	address, port, _ := strings.Cut(value, ":")
	raw, err := hex.DecodeString(address)
	if err != nil || len(raw)%4 != 0 {
		return netip.AddrPort{}, fmt.Errorf("invalid address %q", value)
	}
	for index := 0; index < len(raw); index += 4 {
		binary.NativeEndian.PutUint32(raw[index:], binary.BigEndian.Uint32(raw[index:]))
	}
	number, err := strconv.ParseUint(port, 16, 16)
	if err != nil {
		return netip.AddrPort{}, err
	}
	parsed, ok := netip.AddrFromSlice(raw)
	if !ok {
		return netip.AddrPort{}, fmt.Errorf("invalid address %q", value)
	}
	return netip.AddrPortFrom(parsed.Unmap(), uint16(number)), nil
}
