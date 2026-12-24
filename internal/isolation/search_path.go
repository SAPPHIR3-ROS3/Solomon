package isolation

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

var (
	linuxSystemRoots  = []string{"/usr", "/bin", "/sbin", "/lib", "/lib64", "/etc"}
	darwinSystemRoots = []string{"/usr", "/System", "/Library", "/bin", "/sbin", "/private/etc", "/opt/homebrew", "/opt/local"}
)

func sandboxView(roots []string, backend string) (visible, masked []string) {
	container := backend == "docker" || backend == "podman"
	visible, masked = slices.Clone(roots), hiddenRoots()
	switch {
	case runtime.GOOS == "linux":
		visible = append(visible, linuxSystemRoots...)
		if slices.Contains(roots, "/") {
			masked = append(masked, "/tmp", "/run", "/proc", "/dev")
			if container {
				masked = append(masked, "/sys", "/var/run", "/var/tmp")
			}
		}
	case runtime.GOOS == "darwin" && !container:
		visible = append(visible, darwinSystemRoots...)
	case runtime.GOOS == "windows" && !container:
		for _, key := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
			if path := os.Getenv(key); path != "" {
				visible = append(visible, path)
			}
		}
		for _, paths := range [][]string{visible, masked} {
			for i, path := range paths {
				if real, err := filepath.EvalSymlinks(path); err == nil {
					paths[i] = real
				}
			}
		}
	}
	return visible, masked
}

func sandboxPath(base, roots []string, backend string) string {
	visible, masked := sandboxView(roots, backend)
	var dirs []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		dir = filepath.Clean(dir)
		if slices.Contains(dirs, dir) || !reachable(dir, visible, masked) {
			continue
		}
		dirs = append(dirs, dir)
	}
	for _, dir := range base {
		if !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}

func linuxSandboxPath(roots []string, backend string) string {
	base := []string{"/usr/local/bin", "/usr/bin", "/bin"}
	if runtime.GOOS != "linux" {
		return "/tmp/solomon-tools:" + strings.Join(base, ":")
	}
	return "/tmp/solomon-tools:" + sandboxPath(base, roots, backend)
}

func reachable(dir string, visible, masked []string) bool {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		dir = real
	}
	for _, path := range []string{dir, real} {
		if !within(path, visible) || within(path, masked) {
			return false
		}
	}
	return true
}

func within(path string, roots []string) bool {
	return slices.ContainsFunc(roots, func(root string) bool {
		rel, err := filepath.Rel(root, path)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	})
}
