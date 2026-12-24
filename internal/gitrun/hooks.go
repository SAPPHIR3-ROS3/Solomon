package gitrun

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
)

var (
	ErrHooksUnapproved = errors.New("this repository has commit hooks that run outside the sandbox; review them and commit again")
	ErrHooksChanged    = errors.New("the commit hooks changed after they were shown; review them and commit again")
)

const maxHookPreview = 64 << 10

var commandHooks = map[string][]string{
	"add":      {"post-index-change"},
	"restore":  {"post-index-change"},
	"checkout": {"post-checkout", "post-index-change", "reference-transaction"},
	"commit":   {"pre-commit", "prepare-commit-msg", "commit-msg", "post-index-change", "reference-transaction", "post-commit"},
}

type Hook struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Project bool   `json:"project"`
	Content string `json:"content,omitempty"`
}

type HostHooks struct {
	Digest string `json:"digest"`
	Hooks  []Hook `json:"hooks"`
}

type hookFile struct{ name, path, content string }

func CommitHooks(ctx context.Context, dir string) (*HostHooks, error) {
	plan, err := planCommit(ctx, dir)
	if err != nil || len(plan.hostHooks) == 0 {
		return nil, err
	}
	project, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	result := &HostHooks{Digest: digest(plan.hostHooks)}
	for _, file := range plan.hostHooks {
		hook := Hook{Name: file.name, Path: file.path}
		real, err := filepath.EvalSymlinks(file.path)
		if err == nil && within(project, real) {
			hook.Project = true
			hook.Path, _ = filepath.Rel(project, real)
			hook.Path = filepath.ToSlash(hook.Path)
		} else {
			hook.Content = file.content[:min(len(file.content), maxHookPreview)]
		}
		result.Hooks = append(result.Hooks, hook)
	}
	return result, nil
}

func hooksDirectory(ctx context.Context, dir string) (string, error) {
	output, err := plain(ctx, dir, "rev-parse", "--git-path", "hooks").Output()
	if err != nil {
		return "", fmt.Errorf("find Git hooks: %w", err)
	}
	path := filepath.FromSlash(strings.TrimRight(string(output), "\r\n"))
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	return path, nil
}

func activeHooks(directory, command string) []hookFile {
	var files []hookFile
	add := func(name, path, content string) {
		if !slices.ContainsFunc(files, func(file hookFile) bool { return file.path == path }) {
			files = append(files, hookFile{name, path, content})
		}
	}
	for _, name := range commandHooks[command] {
		path := filepath.Join(directory, name)
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || runtime.GOOS != "windows" && info.Mode()&0111 == 0 {
			continue
		}
		data, err := os.ReadFile(path)
		content := string(data)
		if err != nil || !standardLFSHook(name, content) {
			loader := filepath.Join(directory, "h")
			shared, loaderErr := os.ReadFile(loader)
			if err != nil || loaderErr != nil || !huskyHook(content) {
				add(name, path, content)
				continue
			}
			script := filepath.Join(filepath.Dir(directory), name)
			if data, err := os.ReadFile(script); err == nil {
				add(name, script, string(data))
			}
			add("husky", loader, string(shared))
		}
	}
	return files
}

func huskyHook(content string) bool {
	lines := strings.Fields(strings.ReplaceAll(content, "\r", ""))
	return strings.Join(lines, " ") == `#!/usr/bin/env sh . "${0%/*}/h"` || strings.Join(lines, " ") == `#!/usr/bin/env sh . "$(dirname "$0")/h"`
}

func standardLFSHook(name, content string) bool {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && line[0] != '#' && !strings.HasPrefix(line, "command -v git-lfs ") && line != "git lfs "+name+` "$@"` {
			return false
		}
	}
	return true
}

func hooksOutside(root, directory string, hooks []hookFile) bool {
	real, err := filepath.EvalSymlinks(directory)
	if err != nil || len(hooks) == 0 || within(root, real) {
		return false
	}
	git := isolation.LinkedGitDirectory(root)
	return git == "" || !within(git, real)
}

func digest(files []hookFile) string {
	sum := sha256.New()
	for _, file := range files {
		fmt.Fprintf(sum, "%q %q %q\n", file.name, file.path, file.content)
	}
	return hex.EncodeToString(sum.Sum(nil))
}
