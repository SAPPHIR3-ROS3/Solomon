package vaultsvc

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func systemRoots(owner uint32) []string {
	roots := []string{"/etc", "/usr", "/bin", "/sbin", "/lib", "/lib32", "/lib64", "/boot", "/dev", "/proc", "/sys", "/run",
		"/var/cache", "/var/lib", "/var/log", "/var/run", "/var/spool"}
	if owner != 0 {
		roots = append(roots, "/root")
	}
	return roots
}

func realPath(fd int) (string, error) { return os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd)) }

// heldPath names the open directory itself, wherever it is moved.
func heldPath(fd int, _ unix.Stat_t) string { return fmt.Sprintf("/proc/self/fd/%d", fd) }

func clearAccessList(fd int) error {
	for _, name := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		if err := unix.Fremovexattr(fd, name); err != nil && !errors.Is(err, unix.ENODATA) && !errors.Is(err, unix.ENOTSUP) {
			return err
		}
	}
	return nil
}
