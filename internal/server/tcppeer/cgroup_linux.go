package tcppeer

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"syscall"

	"golang.org/x/sys/unix"
)

// ErrClosed means that the client has already closed the connection.
var ErrClosed = errors.New("the client closed the connection")

// Layout of inet_diag_req_v2 and inet_diag_msg, after the netlink header.
const (
	diagRequestSize  = 56
	diagMessageSize  = 72
	diagAddresses    = 8
	diagCookie       = 48
	diagCgroupID     = 21
	stateEstablished = 1
	stateListen      = 10
)

// Cgroup returns the ID of the cgroup that opened the socket connected from
// local to remote. Unlike the owner of the socket, it is visible for the
// processes of every user.
func Cgroup(local, remote netip.AddrPort) (uint64, error) {
	reply, err := diagnose(local, remote)
	if errors.Is(err, unix.ENOENT) {
		// The kernel answers this also when it has no socket diagnostics.
		if _, missing := Find(local, remote); missing != nil {
			return 0, ErrClosed
		}
		return 0, err
	}
	if err != nil {
		return 0, err
	}
	if reply[1] == stateListen {
		return 0, ErrClosed
	}
	for attributes := reply[diagMessageSize:]; len(attributes) >= unix.SizeofRtAttr; {
		length := int(binary.NativeEndian.Uint16(attributes))
		if length < unix.SizeofRtAttr || length > len(attributes) {
			break
		}
		if binary.NativeEndian.Uint16(attributes[2:]) == diagCgroupID && length >= unix.SizeofRtAttr+8 {
			return binary.NativeEndian.Uint64(attributes[unix.SizeofRtAttr:]), nil
		}
		attributes = attributes[min(len(attributes), (length+3)&^3):]
	}
	if reply[1] != stateEstablished {
		return 0, ErrClosed
	}
	return 0, fmt.Errorf("the kernel does not report the cgroup of sockets")
}

func diagnose(local, remote netip.AddrPort) ([]byte, error) {
	socket, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, unix.NETLINK_SOCK_DIAG)
	if err != nil {
		return nil, err
	}
	defer unix.Close(socket)
	request := make([]byte, unix.SizeofNlMsghdr+diagRequestSize)
	binary.NativeEndian.PutUint32(request, uint32(len(request)))
	binary.NativeEndian.PutUint16(request[4:], unix.SOCK_DIAG_BY_FAMILY)
	binary.NativeEndian.PutUint16(request[6:], unix.NLM_F_REQUEST)
	body := request[unix.SizeofNlMsghdr:]
	body[0], body[1] = unix.AF_INET, unix.IPPROTO_TCP
	if local.Addr().Is6() {
		body[0] = unix.AF_INET6
	}
	binary.NativeEndian.PutUint32(body[4:], ^uint32(0))
	binary.BigEndian.PutUint16(body[diagAddresses:], local.Port())
	binary.BigEndian.PutUint16(body[diagAddresses+2:], remote.Port())
	copy(body[diagAddresses+4:], local.Addr().AsSlice())
	copy(body[diagAddresses+20:], remote.Addr().AsSlice())
	binary.NativeEndian.PutUint64(body[diagCookie:], ^uint64(0))
	if err := unix.Sendto(socket, request, 0, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
		return nil, err
	}
	buffer := make([]byte, 8192)
	size, _, err := unix.Recvfrom(socket, buffer, 0)
	if err != nil {
		return nil, err
	}
	messages, err := syscall.ParseNetlinkMessage(buffer[:size])
	if err != nil {
		return nil, err
	}
	for _, message := range messages {
		switch {
		case message.Header.Type == unix.NLMSG_ERROR && len(message.Data) >= 4:
			return nil, unix.Errno(-int32(binary.NativeEndian.Uint32(message.Data)))
		case message.Header.Type == unix.SOCK_DIAG_BY_FAMILY && len(message.Data) >= diagMessageSize:
			return message.Data, nil
		}
	}
	return nil, fmt.Errorf("unexpected answer from the socket diagnostics of the kernel")
}
