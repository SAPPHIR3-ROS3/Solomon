package childproc

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Self prefers the launch path over os.Executable. On Linux, os.Executable can
// point into an updater's temporary backup after an in-place replacement; that
// path disappears when the updater cleans up its transaction.
func Self() (string, error) {
	if argv0 := strings.TrimSpace(os.Args[0]); argv0 != "" {
		if path, err := exec.LookPath(argv0); err == nil {
			path, err = filepath.Abs(path)
			return Readable(path), err
		}
	}
	return Executable()
}
