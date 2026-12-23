//go:build linux || darwin

// Package peercred identifies the process on the other end of a Unix socket.
package peercred

import "net"

// Peer is the user and process the kernel reports for a connection.
type Peer struct {
	PID int
	UID uint32
}

// Of returns the process on the other end of conn.
func Of(conn *net.UnixConn) (Peer, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return Peer{}, err
	}
	var peer Peer
	var failure error
	if err := raw.Control(func(fd uintptr) { peer, failure = read(int(fd)) }); err != nil {
		return Peer{}, err
	}
	return peer, failure
}
