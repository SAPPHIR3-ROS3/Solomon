package desktopgit

import (
	"os"
	"path/filepath"
)

func InWorkTree(root string) bool {
	dir, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

func IsBareRepository(root string) bool {
	for _, name := range []string{"objects", "refs"} {
		if info, err := os.Stat(filepath.Join(root, name)); err != nil || !info.IsDir() {
			return false
		}
	}
	info, err := os.Stat(filepath.Join(root, "HEAD"))
	return err == nil && !info.IsDir()
}

func RequireGitInWorkTree(root string) (bool, error) {
	if !InWorkTree(root) {
		return false, nil
	}
	return true, RequireGit()
}

func RequireGitInRepository(root string) (bool, error) {
	if !InWorkTree(root) && !IsBareRepository(root) {
		return false, nil
	}
	return true, RequireGit()
}
