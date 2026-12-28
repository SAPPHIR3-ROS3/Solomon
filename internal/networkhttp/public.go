package networkhttp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkpolicy"
)

var reservedNetworks = func() []netip.Prefix {
	var prefixes []netip.Prefix
	for _, cidr := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"::/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "2002::/16", "fec0::/10",
	} {
		prefixes = append(prefixes, netip.MustParsePrefix(cidr))
	}
	return prefixes
}()

// PublicAddress reports whether address is on the internet, outside this
// computer and the networks it is connected to.
var PublicAddress = func(address netip.Addr) bool {
	address = address.Unmap().WithZone("")
	if !address.IsGlobalUnicast() || address.IsPrivate() {
		return false
	}
	for _, reserved := range reservedNetworks {
		if reserved.Contains(address) {
			return false
		}
	}
	local, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, entry := range local {
		if network, ok := entry.(*net.IPNet); ok && network.Contains(address.AsSlice()) {
			return false
		}
	}
	return true
}

// NewPublicTransport reaches only public addresses. It checks the resolved
// address it connects to, so a name cannot lead to a local service, and ignores
// proxies, which would resolve names on their own.
func NewPublicTransport() *http.Transport {
	return &http.Transport{
		DialContext:           dialPublic,
		ForceAttemptHTTP2:     true,
		IdleConnTimeout:       time.Minute,
		MaxIdleConns:          20,
		ResponseHeaderTimeout: 30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
	}
}

func dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	failures := []error{fmt.Errorf("%s has no reachable public address", host)}
	for _, candidate := range addresses {
		if !PublicAddress(candidate) {
			continue
		}
		conn, err := networkpolicy.DialContext(ctx, network, net.JoinHostPort(candidate.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
		failures = append(failures, err)
	}
	return nil, errors.Join(failures...)
}
