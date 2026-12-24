package isolation

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

func LinkedGitDirectory(root string) string {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return ""
	}
	link := filepath.Join(root, ".git")
	if info, err := os.Lstat(link); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	target, found := strings.CutPrefix(readLine(link), "gitdir: ")
	if !found {
		return ""
	}
	entry := resolveFrom(root, target)
	if entry == "" || within(entry, []string{root}) {
		return ""
	}
	entries := filepath.Dir(entry)
	common := filepath.Dir(entries)
	if filepath.Base(entries) != "worktrees" || within(root, []string{common}) {
		return ""
	}
	if resolveFrom(entry, readLine(filepath.Join(entry, "commondir"))) != common || !sameFile(resolveFrom(entry, readLine(filepath.Join(entry, "gitdir"))), link) {
		return ""
	}
	for _, name := range []string{"HEAD", "objects", "refs"} {
		if _, err := os.Stat(filepath.Join(common, name)); err != nil {
			return ""
		}
	}
	return common
}

func PrivateWorkspace(root string) bool {
	home, err := paths.SolomonHome()
	if err != nil {
		return true
	}
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	real, err := filepath.EvalSymlinks(root)
	return err != nil || within(real, []string{home}) && solomonWorktree(root) == ""
}

func solomonWorktree(root string) string {
	home, err := paths.SolomonHome()
	if err != nil {
		return ""
	}
	worktrees, err := filepath.EvalSymlinks(filepath.Join(home, "worktrees"))
	if err != nil {
		return ""
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil || real == worktrees || !within(real, []string{worktrees}) || LinkedGitDirectory(real) == "" {
		return ""
	}
	return real
}

func withGitDirectory(roots []string, root string) []string {
	if git := LinkedGitDirectory(root); git != "" && !slices.Contains(roots, git) {
		return append(roots, git)
	}
	return roots
}

func readLine(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(data), "\r\n")
}

func resolveFrom(base, path string) string {
	if path == "" {
		return ""
	}
	path = filepath.FromSlash(path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(base, path)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	return real
}

func sameFile(left, right string) bool {
	first, err := os.Stat(left)
	if err != nil {
		return false
	}
	second, err := os.Stat(right)
	return err == nil && os.SameFile(first, second)
}
