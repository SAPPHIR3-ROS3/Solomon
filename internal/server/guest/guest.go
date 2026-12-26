// Package guest recognizes the connections that virtual machines and containers
// make to this computer through the programs that carry their network. These
// programs connect from loopback, as if the guest were a program of the user.
package guest

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/tcppeer"
)

var ErrRefused = errors.New("Solomon does not accept connections from virtual machines and containers on this computer")

var carriers = []string{
	"qemu-system", "qemu-kvm", "crosvm", "cloud-hypervisor",
	"virtualboxvm", "vboxheadless", "vboxnetnat",
	"vmware-vmx", "vmnet-natd", "vmnat",
	"slirp4netns", "passt", "pasta", "gvproxy", "vpnkit", "com.docker.backend", "limactl",
}

type connectionKey struct{}

type connection struct {
	once sync.Once
	err  error
}

// ConnContext keeps the answer of Check for the life of a connection.
func ConnContext(ctx context.Context, _ net.Conn) context.Context {
	return context.WithValue(ctx, connectionKey{}, &connection{})
}

// Check returns an error if a guest made r, directly or through a proxy on this
// computer that names its client.
func Check(r *http.Request) error {
	known, ok := r.Context().Value(connectionKey{}).(*connection)
	if !ok {
		known = &connection{}
	}
	known.once.Do(func() { known.err = check(r) })
	if known.err != nil {
		return known.err
	}
	return checkForwarded(r)
}

func check(r *http.Request) error {
	client, server, err := tcppeer.Ends(r)
	if err != nil || (!client.Addr().IsLoopback() && client.Addr() != server.Addr()) {
		return nil
	}
	if carried(client, server) {
		return ErrRefused
	}
	return nil
}

// checkForwarded covers proxies such as Tailscale Serve. When the client they
// name is this computer, the program is one of those connected from that address
// to another address of this computer.
func checkForwarded(r *http.Request) error {
	values := r.Header.Values("X-Forwarded-For")
	if len(values) == 0 {
		return nil
	}
	last := values[len(values)-1]
	client, err := netip.ParseAddr(strings.TrimSpace(last[strings.LastIndex(last, ",")+1:]))
	if err != nil || client.IsLoopback() {
		return nil
	}
	client = client.Unmap().WithZone("")
	own := ownAddresses()
	if !own[client] {
		return nil
	}
	connections, err := tcppeer.Connections()
	if errors.Is(err, errors.ErrUnsupported) {
		return nil
	}
	known := false
	for _, connection := range connections {
		if connection.Local.Addr() != client || !own[connection.Remote.Addr()] {
			continue
		}
		if carried(connection.Local, connection.Remote) {
			return ErrRefused
		}
		known = true
	}
	if !known {
		return ErrRefused
	}
	return nil
}

func ownAddresses() map[netip.Addr]bool {
	own := make(map[netip.Addr]bool)
	addresses, _ := net.InterfaceAddrs()
	for _, address := range addresses {
		if prefix, err := netip.ParsePrefix(address.String()); err == nil {
			own[prefix.Addr().Unmap()] = true
		}
	}
	return own
}

// carrier compares names without their extension. Linux and macOS cut the names
// of processes to at least 15 characters.
func carrier(name string) bool {
	name = strings.TrimSuffix(strings.ToLower(name), ".exe")
	for _, known := range carriers {
		if strings.HasPrefix(name, known) || (len(name) >= 15 && strings.HasPrefix(known, name)) {
			return true
		}
	}
	return false
}
