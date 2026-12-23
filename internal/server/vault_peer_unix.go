//go:build linux || darwin

package server

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
)

// vaultPeerIsCurrentUser finds the client end of a loopback connection in the
// TCP table of the system and compares its user with the daemon's.
func vaultPeerIsCurrentUser(r *http.Request) error {
	address, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return fmt.Errorf("unknown local address")
	}
	server, err := netip.ParseAddrPort(address.String())
	if err != nil {
		return err
	}
	client, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return err
	}
	client = netip.AddrPortFrom(client.Addr().Unmap(), client.Port())
	server = netip.AddrPortFrom(server.Addr().Unmap(), server.Port())
	owner, err := tcpOwner(client, server)
	if err != nil {
		return fmt.Errorf("identify the requesting process: %w", err)
	}
	if owner != uint32(os.Getuid()) {
		return fmt.Errorf("the request comes from another user")
	}
	return nil
}

// authorizeVaultPasswordChange runs the installed solomonh as administrator;
// the system asks for consent on the user's desktop.
func authorizeVaultPasswordChange(ctx context.Context) error {
	helper, err := agentpermissions.InstalledHelper()
	if err != nil {
		return fmt.Errorf("solomonh is not installed: %w", err)
	}
	return agentpermissions.Elevate(ctx, helper, []string{"vault", "authorize", strconv.Itoa(os.Getuid())})
}
