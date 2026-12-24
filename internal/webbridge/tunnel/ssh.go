package tunnel

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const (
	ShimEnv        = "SOLOMON_SSH_SHIM_DIR"
	ShimDirPattern = shimDirPrefix + "*"
	shimDirPrefix  = "solomon-ssh-"
)

var shimTools = []string{"ssh", "scp", "sftp"}

func WriteShims(dir, executable string) error {
	for _, tool := range shimTools {
		path, content, mode := shim(dir, executable, tool)
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			return fmt.Errorf("write %s shim: %w", tool, err)
		}
	}
	return nil
}

func ShimPath(dir, tool string) string {
	path, _, _ := shim(dir, "", tool)
	return path
}

func RunSSH(args []string) int {
	if len(args) == 0 || !slices.Contains(shimTools, args[0]) {
		fmt.Fprintln(os.Stderr, "usage: solomon web-ssh ssh|scp|sftp [arguments]")
		return 2
	}
	real, err := findTool(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 127
	}
	executable, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	argv := []string{real, "-o", "ProxyCommand=" + proxyCommand(executable)}
	if config := fallbackConfig(args[1:]); config != "" {
		argv = append(argv, "-F", config)
	}
	return execTool(real, append(argv, args[1:]...))
}

func findTool(tool string) (string, error) {
	skip := filepath.Clean(os.Getenv(ShimEnv))
	names := []string{tool}
	if runtime.GOOS == "windows" {
		names = []string{tool + ".exe", tool}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" || sameDir(filepath.Clean(dir), skip) || strings.HasPrefix(filepath.Base(dir), shimDirPrefix) {
			continue
		}
		for _, name := range names {
			candidate := filepath.Join(dir, name)
			if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && executableMode(info) {
				return candidate, nil
			}
		}
	}
	return "", fmt.Errorf("%s: %w", tool, exec.ErrNotFound)
}

func sameDir(left, right string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func explicitConfig(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if strings.HasPrefix(arg, "-F") {
			return true
		}
	}
	return false
}
