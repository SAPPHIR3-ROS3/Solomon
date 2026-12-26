// Package tcppeer finds the program on the client end of a TCP connection made
// on this computer.
package tcppeer

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
)

// Socket is the client end of a connection. Linux knows UID and Inode, macOS
// UID and PID, Windows PID.
type Socket struct {
	UID   uint32
	Inode uint64
	PID   int
}

// Connection is an established connection of a program on this computer.
type Connection struct {
	Local, Remote netip.AddrPort
	Socket
}

// Find returns the socket connected from local to remote.
func Find(local, remote netip.AddrPort) (Socket, error) {
	connections, err := Connections()
	if err != nil {
		return Socket{}, err
	}
	for _, connection := range connections {
		if connection.Local == local && connection.Remote == remote {
			return connection.Socket, nil
		}
	}
	return Socket{}, fmt.Errorf("no connection from %s", local)
}

// Ends returns the two addresses of the connection that carries r.
func Ends(r *http.Request) (client, server netip.AddrPort, err error) {
	address, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return client, server, fmt.Errorf("unknown local address")
	}
	if server, err = netip.ParseAddrPort(address.String()); err != nil {
		return client, server, err
	}
	if client, err = netip.ParseAddrPort(r.RemoteAddr); err != nil {
		return client, server, err
	}
	return netip.AddrPortFrom(client.Addr().Unmap(), client.Port()), netip.AddrPortFrom(server.Addr().Unmap(), server.Port()), nil
}
