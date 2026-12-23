//go:build windows

package server

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"golang.org/x/sys/windows"
)

var procGetExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

const tcpTableOwnerPIDAll = 5

type tcpRowOwnerPID struct {
	State, LocalAddr, LocalPort, RemoteAddr, RemotePort, OwningPID uint32
}

// vaultPeerIsCurrentUser finds the process on the client end of a loopback
// connection in the TCP table and compares its user with the daemon's.
func vaultPeerIsCurrentUser(r *http.Request) error {
	local, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return fmt.Errorf("unknown local address")
	}
	_, serverPort, err := net.SplitHostPort(local.String())
	if err != nil {
		return err
	}
	_, clientPort, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return err
	}
	pid, err := loopbackPeerPID(clientPort, serverPort)
	if err != nil {
		return err
	}
	peer, err := processUser(pid)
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

func loopbackPeerPID(clientPort, serverPort string) (uint32, error) {
	client, err := strconv.ParseUint(clientPort, 10, 16)
	if err != nil {
		return 0, err
	}
	server, err := strconv.ParseUint(serverPort, 10, 16)
	if err != nil {
		return 0, err
	}
	size := uint32(0)
	_, _, _ = procGetExtendedTCPTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, tcpTableOwnerPIDAll, 0)
	for attempt := 0; attempt < 4; attempt++ {
		buffer := make([]byte, size+4096)
		size = uint32(len(buffer))
		status, _, _ := procGetExtendedTCPTable.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, tcpTableOwnerPIDAll, 0)
		if status == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
			continue
		}
		if status != 0 {
			return 0, windows.Errno(status)
		}
		count := binary.LittleEndian.Uint32(buffer)
		rowSize := unsafe.Sizeof(tcpRowOwnerPID{})
		for index := uint32(0); index < count; index++ {
			offset := 4 + uintptr(index)*rowSize
			if offset+rowSize > uintptr(len(buffer)) {
				break
			}
			row := (*tcpRowOwnerPID)(unsafe.Pointer(&buffer[offset]))
			if port(row.LocalPort) == uint16(client) && port(row.RemotePort) == uint16(server) && loopback(row.LocalAddr) && loopback(row.RemoteAddr) {
				return row.OwningPID, nil
			}
		}
		return 0, fmt.Errorf("no loopback connection from port %d", client)
	}
	return 0, fmt.Errorf("the TCP table keeps growing")
}

// port converts the network byte order port in the low 16 bits.
func port(value uint32) uint16 { return uint16(value>>8&0xff | value&0xff<<8) }

func loopback(address uint32) bool { return address&0xff == 127 }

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
