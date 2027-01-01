package compile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"solomon/internal/sandbox"
)

func sdkModuleFiles() (map[string][]byte, error) {
	files := map[string][]byte{
		"go.mod": fmt.Appendf(nil, "module %s\n\ngo %s\n", SolomonModulePath, RequiredGoVersion()),
	}
	err := fs.WalkDir(sandbox.SDK, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := sandbox.SDK.ReadFile(name)
		files["internal/sandbox/"+name] = content
		return err
	})
	return files, err
}

// SDKModuleDir writes the SDK sources embedded in this binary to a directory
// named after their contents, so that Go can reuse its build cache.
func SDKModuleDir() (string, error) {
	files, err := sdkModuleFiles()
	if err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	base := filepath.Join(home, ".solomon", "cache", "orchestrate-sdk")
	dir := filepath.Join(base, sdkModuleDigest(files))
	if sdkModuleComplete(dir, files) {
		return dir, nil
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	staging, err := os.MkdirTemp(base, "staging-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staging)
	for name, content := range files {
		path := filepath.Join(staging, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			return "", err
		}
	}
	renameErr := os.Rename(staging, dir)
	if renameErr == nil || sdkModuleComplete(dir, files) {
		return dir, nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.Rename(staging, dir); err != nil && !sdkModuleComplete(dir, files) {
		return "", fmt.Errorf("prepare the orchestrate SDK: %w", err)
	}
	return dir, nil
}

func sdkModuleDigest(files map[string][]byte) string {
	hash := sha256.New()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(hash, "%s %d\n", name, len(files[name]))
		hash.Write(files[name])
	}
	return hex.EncodeToString(hash.Sum(nil))[:16]
}

func sdkModuleComplete(dir string, files map[string][]byte) bool {
	for name, content := range files {
		current, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil || !bytes.Equal(current, content) {
			return false
		}
	}
	return true
}
