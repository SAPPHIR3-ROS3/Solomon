//go:build linux || darwin

package server

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/tcppeer"
)

// vaultPeerIsCurrentUser finds the client end of a loopback connection in the
// TCP table of the system and compares its user with the daemon's.
func vaultPeerIsCurrentUser(r *http.Request) error {
	client, server, err := tcppeer.Ends(r)
	if err != nil {
		return err
	}
	socket, err := tcppeer.Find(client, server)
	if err != nil {
		return fmt.Errorf("identify the requesting process: %w", err)
	}
	if socket.UID != uint32(os.Getuid()) {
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
