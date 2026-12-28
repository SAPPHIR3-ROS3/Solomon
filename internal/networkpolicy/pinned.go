package networkpolicy

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
)

type pinnedHost struct {
	addresses []netip.Addr
	expires   time.Time
}

var pinnedHosts sync.Map

func PinAddresses(host string, addresses []netip.Addr, lifetime time.Duration) {
	pinnedHosts.Store(strings.ToLower(host), pinnedHost{addresses, time.Now().Add(lifetime)})
}

func UnpinAddresses(host string) { pinnedHosts.Delete(strings.ToLower(host)) }

func pinnedAddresses(host string) []netip.Addr {
	value, found := pinnedHosts.Load(strings.ToLower(host))
	if !found {
		return nil
	}
	pinned := value.(pinnedHost)
	if time.Now().After(pinned.expires) {
		pinnedHosts.CompareAndDelete(strings.ToLower(host), value)
		return nil
	}
	return pinned.addresses
}

func dialPinned(ctx context.Context, network, host, port string, dial func(context.Context, string, string) (net.Conn, error)) net.Conn {
	for _, address := range pinnedAddresses(host) {
		if conn, err := dial(ctx, network, net.JoinHostPort(address.String(), port)); err == nil {
			return conn
		}
		if ctx.Err() != nil {
			return nil
		}
	}
	return nil
}
