package gitrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func WorktreeChanges(ctx context.Context, dir string) (string, error) {
	all, err := settings(ctx, dir)
	if err != nil {
		return "", err
	}
	keys := repositoryPrograms(all)
	args := []string{"diff", "--no-ext-diff", "--no-textconv", "--name-status", "-z"}
	if root, ok := sandboxRoot(dir); ok && (len(keys) > 0 && runtime.GOOS != "windows" || len(keys) == 0 && hasSubmodules(root)) {
		if output, _, err := sandboxed(ctx, root, dir, all, args...); err == nil {
			return string(output), nil
		}
	}
	overrides, err := withoutPrograms(keys)
	if err != nil {
		return "", err
	}
	output, err := host(ctx, dir, overrides, append(args, "--ignore-submodules=dirty")...).Output()
	return string(output), err
}

func Write(ctx context.Context, dir string, args ...string) error {
	position := slices.IndexFunc(args, func(arg string) bool { return !strings.HasPrefix(arg, "--") })
	if position < 0 {
		return errors.New("missing Git command")
	}
	command := args[position]
	all, err := settings(ctx, dir)
	if err != nil {
		return err
	}
	hooks, err := hooksDirectory(ctx, dir)
	if err != nil {
		return err
	}
	if active := activeHooks(hooks, command); len(repositoryPrograms(all)) > 0 || len(active) > 0 {
		root, ok := sandboxRoot(dir)
		if !ok || runtime.GOOS == "windows" || hooksOutside(root, hooks, active) {
			return ErrRepositoryPrograms
		}
		_, problems, err := sandboxed(ctx, root, dir, all, args...)
		return withDetail(err, problems)
	}
	cmd := host(ctx, dir, nil, args...)
	cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0")
	output, err := cmd.CombinedOutput()
	return withDetail(err, output)
}

func CheckoutPrograms(ctx context.Context, dir string) error {
	all, err := settings(ctx, dir)
	if err == nil && len(repositoryPrograms(all)) > 0 {
		return ErrRepositoryPrograms
	}
	return err
}

func Host(ctx context.Context, dir string, args ...string) *exec.Cmd {
	return host(ctx, dir, nil, args...)
}

func hasSubmodules(root string) bool {
	_, err := os.Lstat(filepath.Join(root, ".gitmodules"))
	return err == nil
}

func withDetail(err error, output []byte) error {
	if detail := strings.TrimSpace(string(bytes.ToValidUTF8(output, []byte("?")))); err != nil && detail != "" {
		return fmt.Errorf("%w: %s", err, detail)
	}
	return err
}
