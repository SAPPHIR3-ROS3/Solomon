//go:build windows || linux || darwin

package vaultsvc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// Launcher starts Solomon daemons from verified, protected copies and
// remembers them: only these processes may use the vault.
type Launcher struct {
	Root string
	// Unsigned accepts any binary and skips process hardening. It is set only
	// for the protected local test helper, so development daemons can be
	// debugged.
	Unsigned bool
	// Manifests holds the signed checksum manifests binaries are checked
	// against.
	Manifests *Manifests

	// launching serializes installs with cleanup, so a fresh copy is never
	// removed before its daemon is registered.
	launching sync.Mutex
	mu        sync.Mutex
	daemons   map[uint32]*daemon
}

// NewLauncher serves daemons from the protected daemon directory next to
// solomonh.
func NewLauncher(unsigned bool) (*Launcher, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	root := filepath.Join(filepath.Dir(executable), DaemonDirectory)
	launcher := &Launcher{
		Root:     root,
		Unsigned: unsigned,
		Manifests: &Manifests{
			Dir:    filepath.Join(root, ".manifests"),
			Fetch:  updater.ReleaseManifest,
			Verify: updater.VerifyManifestSignature,
			MkDir:  ensureDir,
		},
		daemons: map[uint32]*daemon{},
	}
	launcher.adopt()
	return launcher, nil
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
func (l *Launcher) install(ctx context.Context, source io.Reader, version string) (string, error) {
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
		allowed, err := l.Manifests.Allows(ctx, strings.TrimSpace(version), runtime.GOOS, runtime.GOARCH, digest)
		if err != nil {
			return "", fmt.Errorf("verify Solomon %s: %w", version, err)
		}
		if !allowed {
			return "", &vault.Error{Code: vault.CodeDenied, Message: fmt.Sprintf("this Solomon binary is not a signed release binary of %s", version)}
		}
	}
	dir := filepath.Join(l.Root, digest)
	if _, err := os.Lstat(l.image(digest, l.Unsigned)); err == nil {
		return digest, nil
	}
	if err := ensureDir(dir); err != nil {
		return "", err
	}
	return digest, l.place(stage.Name(), dir)
}

// recordName lists the running daemons, so a restarted service (update,
// reinstall) still recognizes them. It lives in the protected daemon
// directory, which only administrators and the service can write.
const recordName = ".daemons.json"

func (l *Launcher) writeRecords(records []daemonRecord) error {
	data, err := json.Marshal(records)
	if err != nil {
		return err
	}
	stage, err := os.CreateTemp(l.Root, ".stage-*")
	if err != nil {
		return err
	}
	defer os.Remove(stage.Name())
	_, err = stage.Write(data)
	if err = errors.Join(err, stage.Close()); err != nil {
		return err
	}
	return os.Rename(stage.Name(), filepath.Join(l.Root, recordName))
}

func errorResponse(err error) vault.Response {
	var coded *vault.Error
	if errors.As(err, &coded) {
		return failure(coded.Code, coded.Message)
	}
	return failure(vault.CodeInternal, err.Error())
}
