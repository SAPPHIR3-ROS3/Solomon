//go:build windows

package vaultsvc

import (
	"context"
	"errors"
	"io"
	"log"
	"time"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"golang.org/x/sys/windows"
)

// pipeSDDL: SYSTEM and administrators full, authenticated users read/write,
// AppContainer sandboxes denied.
const pipeSDDL = "D:P(D;;GA;;;AC)(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x12019b;;;AU)"

const pipeRejectRemote = 0x00000008

// Serve answers vault requests on vault.PipeName until ctx ends.
func Serve(ctx context.Context, service *Service, launcher *Launcher) error {
	descriptor, err := windows.SecurityDescriptorFromString(pipeSDDL)
	if err != nil {
		return err
	}
	attributes := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: descriptor}
	name, err := windows.UTF16PtrFromString(vault.PipeName)
	if err != nil {
		return err
	}
	mode := uint32(windows.PIPE_ACCESS_DUPLEX | windows.FILE_FLAG_FIRST_PIPE_INSTANCE)
	for ctx.Err() == nil {
		h, err := windows.CreateNamedPipe(name, mode, windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|pipeRejectRemote, windows.PIPE_UNLIMITED_INSTANCES, 64<<10, 64<<10, 0, attributes)
		if err != nil {
			return err
		}
		mode = windows.PIPE_ACCESS_DUPLEX
		stop := context.AfterFunc(ctx, func() { _ = windows.CloseHandle(h) })
		err = windows.ConnectNamedPipe(h, nil)
		if !stop() {
			return ctx.Err()
		}
		if err != nil && err != windows.ERROR_PIPE_CONNECTED {
			_ = windows.CloseHandle(h)
			continue
		}
		go handleConnection(ctx, h, service, launcher)
	}
	return ctx.Err()
}

func handleConnection(ctx context.Context, h windows.Handle, service *Service, launcher *Launcher) {
	defer windows.CloseHandle(h)
	conn := &pipeConn{h: h}
	var request vault.Request
	if err := vault.ReadMessage(conn, &request); err != nil {
		return
	}
	_ = vault.WriteMessage(conn, respond(ctx, h, request, service, launcher))
}

func respond(ctx context.Context, h windows.Handle, request vault.Request, service *Service, launcher *Launcher) vault.Response {
	if request.Protocol != vault.ProtocolVersion {
		return service.Handle(Caller{}, request)
	}
	if request.Op == vault.OpAuthorize {
		if err := authorizeAdministrator(h, request.Key, service); err != nil {
			log.Printf("vault authorization refused: %v", err)
			return errorResponse(err)
		}
		return vault.Response{Protocol: vault.ProtocolVersion, OK: true}
	}
	if request.Op == vault.OpLaunch {
		launchCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		pid, err := launcher.Launch(launchCtx, h, request.Launch)
		if err != nil {
			log.Printf("vault launch refused: %v", err)
			return errorResponse(err)
		}
		return vault.Response{Protocol: vault.ProtocolVersion, OK: true, PID: pid}
	}
	var pid uint32
	if err := windows.GetNamedPipeClientProcessId(h, &pid); err != nil {
		return errorResponse(err)
	}
	user, ok := launcher.Caller(pid)
	if !ok {
		return errorResponse(vault.ErrDenied)
	}
	dir, release, err := vaultDir(user)
	if err != nil {
		log.Printf("vault directory for %s: %v", user, err)
		return errorResponse(err)
	}
	defer release()
	return service.Handle(Caller{User: user, Dir: dir}, request)
}

func errorResponse(err error) vault.Response {
	var coded *vault.Error
	if errors.As(err, &coded) {
		return failure(coded.Code, coded.Message)
	}
	return failure(vault.CodeInternal, err.Error())
}

type pipeConn struct{ h windows.Handle }

func (p *pipeConn) Read(b []byte) (int, error) {
	var n uint32
	err := windows.ReadFile(p.h, b, &n, nil)
	if errors.Is(err, windows.ERROR_BROKEN_PIPE) {
		return int(n), io.EOF
	}
	return int(n), err
}

func (p *pipeConn) Write(b []byte) (int, error) {
	var n uint32
	err := windows.WriteFile(p.h, b, &n, nil)
	return int(n), err
}
