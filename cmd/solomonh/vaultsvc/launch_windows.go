//go:build windows

package vaultsvc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"golang.org/x/sys/windows"
)

// daemonDirSDDL: administrators and SYSTEM own the protected daemon copies;
// users and AppContainer sandboxes may only read and run them.
const daemonDirSDDL = "O:BAD:P(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)(A;OICI;0x1200a9;;;BU)(A;OICI;0x1200a9;;;AC)"

// Launcher starts Solomon daemons from verified, protected copies and
// remembers them: only these processes may use the vault.
type Launcher struct {
	Root string
	// Unsigned accepts any binary and skips process hardening. It is set only
	// for the protected local test helper, so development daemons can be
	// debugged.
	Unsigned bool
	// Manifest returns the verified checksum manifest of a release tag.
	Manifest func(ctx context.Context, tag string) ([]byte, error)

	// launching serializes installs with cleanup, so a fresh copy is never
	// removed before its daemon is registered.
	launching sync.Mutex
	mu        sync.Mutex
	daemons   map[uint32]*daemon
}

type daemon struct {
	process windows.Handle
	sid     string
	digest  string
	// unsigned: started without hardening by the local test helper.
	unsigned bool
}

// NewLauncher serves daemons from <dir of solomonh>\daemon.
func NewLauncher(unsigned bool) (*Launcher, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	launcher := &Launcher{
		Root:     filepath.Join(filepath.Dir(executable), "daemon"),
		Unsigned: unsigned,
		Manifest: func(ctx context.Context, tag string) ([]byte, error) {
			_, manifest, err := updater.SignedManifest(ctx, tag)
			return manifest, err
		},
		daemons: map[uint32]*daemon{},
	}
	launcher.adopt()
	return launcher, nil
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
	image := filepath.Join(l.Root, digest, "solomon.exe")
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

// cleanupLocked removes daemon copies that no running daemon of any user
// uses. The caller holds l.launching.
func (l *Launcher) cleanupLocked() {
	l.mu.Lock()
	used := map[string]bool{}
	for _, current := range l.daemons {
		used[current.digest] = true
	}
	l.mu.Unlock()
	entries, err := os.ReadDir(l.Root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !used[entry.Name()] && !strings.HasPrefix(entry.Name(), ".") {
			_ = os.RemoveAll(filepath.Join(l.Root, entry.Name()))
		}
	}
}

// install copies the binary from the caller's open handle while hashing it,
// so the verified bytes are exactly the bytes that run.
func (l *Launcher) install(ctx context.Context, source *os.File, version string) (string, error) {
	if err := ensureDir(l.Root); err != nil {
		return "", err
	}
	stage, err := os.CreateTemp(l.Root, ".stage-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(stage.Name())
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(stage, hash), source); err != nil {
		_ = stage.Close()
		return "", err
	}
	if err := stage.Close(); err != nil {
		return "", err
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	if !l.Unsigned {
		manifest, err := l.Manifest(ctx, strings.TrimSpace(version))
		if err != nil {
			return "", fmt.Errorf("verify Solomon %s: %w", version, err)
		}
		if !manifestAllows(manifest, strings.TrimSpace(version), "windows", runtime.GOARCH, digest) {
			return "", &vault.Error{Code: vault.CodeDenied, Message: fmt.Sprintf("this solomon.exe is not a signed release binary of %s", version)}
		}
	}
	dir := filepath.Join(l.Root, digest)
	target := filepath.Join(dir, "solomon.exe")
	if _, err := os.Lstat(target); err == nil {
		return digest, nil
	}
	if err := ensureDir(dir); err != nil {
		return "", err
	}
	return digest, os.Rename(stage.Name(), target)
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
