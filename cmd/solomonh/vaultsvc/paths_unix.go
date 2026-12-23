//go:build linux || darwin

package vaultsvc

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"sync"

	"golang.org/x/sys/unix"
)

// heldDir is a vault directory kept open. Files are reached through it
// (heldPath), so renaming or replacing any part of the path in the user's home
// never leads the service elsewhere.
type heldDir struct {
	file          *os.File
	device, inode uint64
	path          string
}

// vaultDirs opens and secures the vault directories, one per user.
type vaultDirs struct {
	mu   sync.Mutex
	held map[string]*heldDir
}

// open resolves and secures <home>/.solomon/vault for id. The home comes from
// the user database, never from the caller.
func (d *vaultDirs) open(id string) (string, error) {
	uid, err := strconv.ParseUint(id, 10, 32)
	if err != nil {
		return "", err
	}
	account, err := user.LookupId(id)
	if err != nil {
		return "", err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	next, err := openVaultDir(filepath.Join(account.HomeDir, ".solomon"), uint32(uid), 0)
	if err != nil {
		return "", err
	}
	if current := d.held[id]; current != nil {
		if current.device == next.device && current.inode == next.inode {
			_ = next.file.Close()
			return current.path, nil
		}
		_ = current.file.Close()
	}
	if d.held == nil {
		d.held = map[string]*heldDir{}
	}
	d.held[id] = next
	return next.path, nil
}

// openVaultDir opens the vault directory in home, a directory of owner, and
// creates it when missing. It must belong to service with no access for
// anybody else, contents included: a directory the user put in its place could
// expose the vault.
func openVaultDir(home string, owner, service uint32) (*heldDir, error) {
	homeFile, err := os.OpenFile(home, os.O_RDONLY|unix.O_DIRECTORY, 0)
	if err != nil {
		return nil, fmt.Errorf("Solomon home: %w", err)
	}
	defer homeFile.Close()
	homeFD := int(homeFile.Fd())
	var stat unix.Stat_t
	if err := unix.Fstat(homeFD, &stat); err != nil {
		return nil, err
	}
	if stat.Uid != owner {
		return nil, fmt.Errorf("Solomon home %s belongs to user %d", home, stat.Uid)
	}
	real, err := realPath(homeFD)
	if err != nil {
		return nil, err
	}
	if sensitive(real, systemRoots(owner)) {
		return nil, fmt.Errorf("refusing vault location %s", real)
	}
	if err := unix.Mkdirat(homeFD, "vault", 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("create the vault directory in %s: %w", real, err)
	}
	fd, err := unix.Openat(homeFD, "vault", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("vault directory in %s: %w", real, err)
	}
	dir := &heldDir{file: os.NewFile(uintptr(fd), filepath.Join(real, "vault"))}
	if err := dir.secure(service); err != nil {
		_ = dir.file.Close()
		return nil, fmt.Errorf("vault directory %s: %w (remove it to let Solomon recreate it)", dir.file.Name(), err)
	}
	return dir, nil
}

func (d *heldDir) secure(service uint32) error {
	fd := int(d.file.Fd())
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		return err
	}
	if stat.Uid != service || stat.Mode&0o777 != 0o700 {
		return fmt.Errorf("unexpected owner %d or mode %o", stat.Uid, stat.Mode&0o777)
	}
	// Access lists inherited from the user's directory would add readers.
	if err := clearAccessList(fd); err != nil {
		return fmt.Errorf("clear the access list: %w", err)
	}
	entries, err := d.file.Readdirnames(-1)
	if err != nil {
		return err
	}
	for _, name := range entries {
		var entry unix.Stat_t
		if err := unix.Fstatat(fd, name, &entry, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return err
		}
		if entry.Uid != service {
			return fmt.Errorf("%s belongs to user %d", name, entry.Uid)
		}
	}
	d.device, d.inode = uint64(stat.Dev), stat.Ino
	d.path = heldPath(fd, stat)
	return nil
}
