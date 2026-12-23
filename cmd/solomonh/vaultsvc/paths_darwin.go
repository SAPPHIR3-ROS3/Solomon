package vaultsvc

import (
	"bytes"
	"fmt"
	"unsafe"

	"golang.org/x/sys/unix"
)

func systemRoots(owner uint32) []string {
	roots := []string{"/System", "/Library", "/usr", "/bin", "/sbin", "/dev", "/private/etc",
		"/private/var/db", "/private/var/log", "/private/var/run"}
	if owner != 0 {
		roots = append(roots, "/private/var/root")
	}
	return roots
}

func realPath(fd int) (string, error) {
	buffer := make([]byte, 4096)
	if _, _, errno := unix.Syscall(unix.SYS_FCNTL, uintptr(fd), unix.F_GETPATH, uintptr(unsafe.Pointer(&buffer[0]))); errno != 0 {
		return "", errno
	}
	path, _, _ := bytes.Cut(buffer, []byte{0})
	return string(path), nil
}

// heldPath names the open directory itself, wherever it is moved: macOS
// resolves /.vol/<device>/<inode> without walking the path.
func heldPath(_ int, stat unix.Stat_t) string { return fmt.Sprintf("/.vol/%d/%d", stat.Dev, stat.Ino) }

func clearAccessList(fd int) error {
	// chmod_extended(2) as chmodx_np(3) calls it: owner and group unchanged,
	// and the access list 1, _FILESEC_REMOVE_ACL.
	const unchanged, removeACL = 0xffffff9b, 1 // KAUTH_UID_NONE: (uid_t)-101
	if _, _, errno := unix.Syscall6(unix.SYS_FCHMOD_EXTENDED, uintptr(fd), unchanged, unchanged, 0o700, removeACL, 0); errno != 0 {
		return errno
	}
	return nil
}
