//go:build windows

package vaultsvc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"golang.org/x/sys/windows"
)

// daemonDirSDDL: administrators and SYSTEM own the protected daemon copies;
// users and AppContainer sandboxes may only read and run them.
const daemonDirSDDL = "O:BAD:P(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)(A;OICI;0x1200a9;;;BU)(A;OICI;0x1200a9;;;AC)"

// DaemonDirectory is the directory of the daemon copies, next to solomonh.exe.
const (
	DaemonDirectory = "daemon"
	imageName       = "solomon.exe"
)

type daemon struct {
	process windows.Handle
	sid     string
	digest  string
	// unsigned: started without hardening by the local test helper.
	unsigned bool
}

// Caller returns the user of a daemon this launcher started, if pid is one.
// The retained process handle keeps the PID from being reused.
func (l *Launcher) Caller(pid uint32) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	current := l.daemons[pid]
	if current == nil {
		return "", false
	}
	if event, err := windows.WaitForSingleObject(current.process, 0); err != nil || event != uint32(windows.WAIT_TIMEOUT) {
		return "", false
	}
	return current.sid, true
}

// Launch starts the daemon described by request as the user on the other end
// of pipe.
func (l *Launcher) Launch(ctx context.Context, pipe windows.Handle, request *vault.Launch) (int, error) {
	if request == nil || !filepath.IsAbs(request.Executable) || !filepath.IsAbs(request.Log) {
		return 0, &vault.Error{Code: vault.CodeInvalid, Message: "launch needs absolute executable and log paths"}
	}
	l.launching.Lock()
	defer l.launching.Unlock()
	client, err := impersonate(pipe, request)
	if err != nil {
		return 0, err
	}
	defer client.close()
	digest, err := l.install(ctx, client.executable, request.Version)
	if err != nil {
		return 0, err
	}
	image := l.image(digest, l.Unsigned)
	if !l.Unsigned {
		if err := client.protect(); err != nil {
			return 0, err
		}
	}
	process, pid, err := l.start(client, image, request)
	if err != nil {
		return 0, err
	}
	l.mu.Lock()
	l.daemons[pid] = &daemon{process: process, sid: client.sid, digest: digest}
	l.recordLocked()
	l.mu.Unlock()
	go l.watch(pid, process)
	l.cleanupLocked()
	return int(pid), nil
}

func (l *Launcher) watch(pid uint32, process windows.Handle) {
	_, _ = windows.WaitForSingleObject(process, windows.INFINITE)
	l.mu.Lock()
	delete(l.daemons, pid)
	l.recordLocked()
	l.mu.Unlock()
	_ = windows.CloseHandle(process)
	l.launching.Lock()
	l.cleanupLocked()
	l.launching.Unlock()
}

// image is the file a daemon runs from.
func (l *Launcher) image(digest string, _ bool) string {
	return filepath.Join(l.Root, digest, imageName)
}

// place moves a verified copy to dir.
func (l *Launcher) place(stage, dir string) error {
	return os.Rename(stage, filepath.Join(dir, imageName))
}

func ensureDir(dir string) error {
	descriptor, err := windows.SecurityDescriptorFromString(daemonDirSDDL)
	if err != nil {
		return err
	}
	attributes := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: descriptor}
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	if err := windows.CreateDirectory(name, attributes); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return err
	}
	handle, err := lockDir(dir)
	if err != nil {
		return err
	}
	return windows.CloseHandle(handle)
}
