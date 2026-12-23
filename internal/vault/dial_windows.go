//go:build windows

package vault

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// PipeName is the vault channel. The solomonh service (SolomonWFP) serves it.
const PipeName = `\\.\pipe\solomon-vault`

const serviceName = "SolomonWFP"

// Installed reports whether this system has the vault service: Solomon always
// comes with it.
func Installed() bool { return true }

// launchFiles sends none: the service opens the files as the calling user.
func launchFiles(Launch) ([]*os.File, error) { return nil, nil }

func dialService(ctx context.Context) (io.ReadWriteCloser, error) {
	return dial(ctx, windows.SECURITY_IDENTIFICATION)
}

// dialLauncher lets the service impersonate Solomon: starting the daemon as
// the calling user needs that user's token at impersonation level.
func dialLauncher(ctx context.Context) (io.ReadWriteCloser, error) {
	return dial(ctx, windows.SECURITY_IMPERSONATION)
}

func dial(ctx context.Context, level uint32) (io.ReadWriteCloser, error) {
	name, err := windows.UTF16PtrFromString(PipeName)
	if err != nil {
		return nil, err
	}
	var h windows.Handle
	for {
		h, err = windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.SECURITY_SQOS_PRESENT|level, 0)
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err != nil {
		return nil, err
	}
	if err := verifyServer(h); err != nil {
		_ = windows.CloseHandle(h)
		return nil, err
	}
	return &pipe{h: h}, nil
}

// verifyServer refuses a pipe that another process created before the
// service: secrets are only sent to the SolomonWFP service process.
func verifyServer(h windows.Handle) error {
	var server uint32
	if err := windows.GetNamedPipeServerProcessId(h, &server); err != nil {
		return err
	}
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(manager)
	nameUTF16, err := windows.UTF16PtrFromString(serviceName)
	if err != nil {
		return err
	}
	service, err := windows.OpenService(manager, nameUTF16, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return fmt.Errorf("open %s: %w", serviceName, err)
	}
	defer windows.CloseServiceHandle(service)
	var status windows.SERVICE_STATUS_PROCESS
	var needed uint32
	if err := windows.QueryServiceStatusEx(service, windows.SC_STATUS_PROCESS_INFO, (*byte)(unsafe.Pointer(&status)), uint32(unsafe.Sizeof(status)), &needed); err != nil {
		return err
	}
	if status.CurrentState != windows.SERVICE_RUNNING || status.ProcessId != server {
		return fmt.Errorf("%s is not served by the %s service", PipeName, serviceName)
	}
	return nil
}

type pipe struct {
	h     windows.Handle
	close sync.Once
}

func (p *pipe) Read(b []byte) (int, error) {
	var n uint32
	err := windows.ReadFile(p.h, b, &n, nil)
	if errors.Is(err, windows.ERROR_BROKEN_PIPE) {
		return int(n), io.EOF
	}
	return int(n), err
}

func (p *pipe) Write(b []byte) (int, error) {
	var n uint32
	err := windows.WriteFile(p.h, b, &n, nil)
	return int(n), err
}

// Close is idempotent: a closed handle value may be reused by the system.
func (p *pipe) Close() error {
	err := error(nil)
	p.close.Do(func() { err = windows.CloseHandle(p.h) })
	return err
}
