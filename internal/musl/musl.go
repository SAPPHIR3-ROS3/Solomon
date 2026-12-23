// Package musl tells Linux systems built on musl, such as Alpine, from those
// built on glibc: programs linked for one do not run on the other.
package musl

import (
	"debug/elf"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// System reports whether the programs of this system use musl.
var System = sync.OnceValue(func() bool { return runtime.GOOS == "linux" && usesMusl("/bin/sh") })

// usesMusl looks at the loader the program names: the loader of the other
// library may be installed as well, for compatibility.
func usesMusl(program string) bool {
	file, err := elf.Open(program)
	if err != nil {
		return false
	}
	defer file.Close()
	for _, segment := range file.Progs {
		if segment.Type == elf.PT_INTERP {
			loader, err := io.ReadAll(io.LimitReader(segment.Open(), 4096))
			return err == nil && strings.HasPrefix(filepath.Base(string(loader)), "ld-musl-")
		}
	}
	return false
}
