//go:build linux || darwin

package agentpermissions

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/gofrs/flock"
)

func IsAdministrator() bool { return os.Geteuid() == 0 }

func installedPaths() (string, string) {
	if runtime.GOOS == "darwin" {
		return "/Library/PrivilegedHelperTools/org.solomon.solomonh", "/private/var/db/solomon-agent-permissions"
	}
	return "/usr/local/libexec/solomon/solomonh", "/etc/solomon-agent-permissions"
}

// StoreDirectory holds the Agent Permissions policy.
func StoreDirectory() string {
	_, directory := installedPaths()
	return directory
}

func protectedUnixPath(path string, directory bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 || info.Mode().Perm()&0022 != 0 ||
		(directory && !info.IsDir()) || (!directory && !info.Mode().IsRegular()) {
		return fmt.Errorf("%s is not a protected system path", path)
	}
	parent := filepath.Dir(path)
	if parent == path {
		return nil
	}
	return protectedUnixPath(parent, true)
}

func InstalledHelper() (string, error) {
	path, _ := installedPaths()
	return path, protectedUnixPath(path, false)
}

func readLocalTestMarker(path string) ([]byte, error) {
	if err := protectedUnixPath(path, false); err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, 128))
}

func readProtected() ([]byte, error) {
	_, directory := installedPaths()
	path := filepath.Join(directory, "policy.json")
	if err := protectedUnixPath(path, false); err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, 4096))
}

func updateProtected(update func() ([]byte, error)) error {
	_, directory := installedPaths()
	if err := protectedUnixPath(filepath.Dir(directory), true); err != nil {
		return err
	}
	if err := os.Mkdir(directory, 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := protectedUnixPath(directory, true); err != nil {
		return err
	}
	lock := flock.New(filepath.Join(directory, "policy.lock"))
	deadline := time.Now().Add(5 * time.Second)
	for {
		locked, err := lock.TryLock()
		if err != nil {
			return err
		}
		if locked {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("Agent Permissions state is busy")
		}
		time.Sleep(25 * time.Millisecond)
	}
	defer lock.Unlock()
	data, err := update()
	if err != nil || data == nil {
		return err
	}
	file, err := os.CreateTemp(directory, ".policy-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Chmod(0644), file.Sync(), file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), filepath.Join(directory, "policy.json")); err != nil {
		return err
	}
	dir, err := os.Open(directory)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
