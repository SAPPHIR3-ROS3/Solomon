//go:build !windows

package networkhealth

import (
	"context"
	"net"
	"net/netip"
)

func uncachedLookup(ctx context.Context, host string) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	return (&net.Resolver{PreferGo: true}).LookupNetIP(ctx, "ip", host)
}
