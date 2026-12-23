//go:build !windows

package paths

import (
	"os"
	"syscall"
)

// KeepPrivate closes a file that may hold secrets to the other users: an
// editor or a restored backup may have left it open. Files of other users stay
// as they are, and so does a missing file.
func KeepPrivate(path string) error {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 == 0 {
		return nil
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || int(stat.Uid) != os.Geteuid() {
		return nil
	}
	return os.Chmod(path, info.Mode().Perm()&0o700)
}
