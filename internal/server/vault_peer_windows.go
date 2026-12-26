//go:build windows

package server

import (
	"context"
	"fmt"
	"net/http"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/tcppeer"
	"golang.org/x/sys/windows"
)

// vaultPeerIsCurrentUser finds the process on the client end of a loopback
// connection in the TCP table and compares its user with the daemon's.
func vaultPeerIsCurrentUser(r *http.Request) error {
	client, server, err := tcppeer.Ends(r)
	if err != nil {
		return err
	}
	if !client.Addr().IsLoopback() || !server.Addr().IsLoopback() {
		return fmt.Errorf("the request does not come from this computer")
	}
	socket, err := tcppeer.Find(client, server)
	if err != nil {
		return err
	}
	peer, err := processUser(uint32(socket.PID))
	if err != nil {
		return fmt.Errorf("identify the requesting process: %w", err)
	}
	self, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	if !windows.EqualSid(peer, self.User.Sid) {
		return fmt.Errorf("the request comes from another user")
	}
	return nil
}

func processUser(pid uint32) (*windows.SID, error) {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(process)
	var token windows.Token
	if err := windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token); err != nil {
		return nil, err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return nil, err
	}
	return user.User.Sid.Copy()
}

// authorizeVaultPasswordChange runs the installed solomonh elevated; the UAC
// prompt appears on the user's desktop.
func authorizeVaultPasswordChange(ctx context.Context) error {
	helper, err := agentpermissions.InstalledHelper()
	if err != nil {
		return fmt.Errorf("solomonh is not installed: %w", err)
	}
	self, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	return agentpermissions.Elevate(ctx, helper, []string{"vault", "authorize", self.User.Sid.String()})
}
