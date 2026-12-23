package vaultsvc

import (
	"debug/elf"
	"slices"
	"strings"
)

// loaderVariables make the C library or a desktop library load code or data a
// user names. The first ones end in "_": every variable that starts so.
var loaderVariables = []string{
	"LD_", "MALLOC_", "GCONV_PATH", "GETCONF_DIR", "GLIBC_TUNABLES", "LOCPATH", "NLSPATH", "HOSTALIASES", "RESOLV_HOST_CONF",
	"GIO_EXTRA_MODULES", "GIO_MODULE_DIR", "GTK_MODULES", "GTK_PATH", "GTK_IM_MODULE_FILE", "GDK_PIXBUF_MODULE_FILE", "GDK_PIXBUF_MODULEDIR",
}

// loaderSafe removes from env what would load foreign code into the daemon.
// The kernel does not do that for it, as it does for setuid programs. The
// static Solomon ignores these variables, so its terminals keep them.
func loaderSafe(image string, env []string) []string {
	if static(image) {
		return env
	}
	return slices.DeleteFunc(env, func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.ContainsFunc(loaderVariables, func(variable string) bool {
			return name == variable || strings.HasSuffix(variable, "_") && strings.HasPrefix(name, variable)
		})
	})
}

func static(image string) bool {
	file, err := elf.Open(image)
	if err != nil {
		return false
	}
	defer file.Close()
	return !slices.ContainsFunc(file.Progs, func(program *elf.Prog) bool { return program.Type == elf.PT_INTERP })
}
