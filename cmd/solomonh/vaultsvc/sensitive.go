package vaultsvc

import (
	"path/filepath"
	"strings"
)

// sensitive reports whether path is, or lies inside, a system location where
// the privileged service must never create or write vault files.
func sensitive(path string, roots []string) bool {
	clean := strings.ToLower(filepath.Clean(path))
	if filepath.Dir(clean) == clean {
		return true
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		root = strings.ToLower(filepath.Clean(root))
		if clean == root || strings.HasPrefix(clean, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
