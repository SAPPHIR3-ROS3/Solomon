package filechanges

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

const (
	maxCopiedFileBytes = 16 << 20
	maxFolderEntries   = 10_000
	maxFolderBytes     = 256 << 20
)

var errFolderTooLarge = errors.New("folder is too large to track")

// folderPaths lists the files to snapshot in a folder. A folder outside Git
// that is too large is left out, and stays out of the snapshot taken after the
// tool so that its files are never reported as new.
func (s *Snapshot) folderPaths(folder string, oversized map[string]bool) ([]string, error) {
	folder = filepath.Clean(folder)
	if oversized[folder] {
		s.oversized[folder] = true
		return nil, nil
	}
	names, err := gitPaths(folder)
	if err == nil {
		return names, nil
	}
	logging.Diagnostic("file change tracking filesystem fallback", map[string]any{"reason": "git_failed"})
	names, err = walkPaths(folder)
	if errors.Is(err, errFolderTooLarge) {
		logging.Diagnostic("file change tracking skipped a large folder", map[string]any{"max_entries": maxFolderEntries, "max_bytes": maxFolderBytes})
		s.oversized[folder] = true
		return nil, nil
	}
	return names, err
}

func gitPaths(root string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := childproc.CommandContext(ctx, "git", "-C", root, "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", ".")
	started := time.Now()
	output, err := cmd.Output()
	logging.ProcessFinished(ctx, cmd, "filechanges.list", started, err)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, name := range strings.Split(string(output), "\x00") {
		if name != "" && !IsInternalSnapshotPath(filepath.Join(root, name)) {
			names = append(names, filepath.FromSlash(name))
		}
	}
	return names, nil
}

func walkPaths(root string) ([]string, error) {
	var names []string
	entries, size := 0, int64(0)
	home, _ := os.UserHomeDir()
	shallow := root == filepath.Clean(home) || root == string(filepath.Separator)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrPermission) {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			return err
		}
		if entries++; entries > maxFolderEntries {
			return errFolderTooLarge
		}
		if d.IsDir() {
			if (shallow && path != root) || skipSnapshotDirectory(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if info, err := d.Info(); err == nil && info.Size() <= maxCopiedFileBytes {
			if size += info.Size(); size > maxFolderBytes {
				return errFolderTooLarge
			}
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		names = append(names, rel)
		return nil
	})
	return names, err
}

func skipSnapshotDirectory(name string) bool {
	if strings.HasPrefix(name, "solomon-changes-") {
		return true
	}
	switch name {
	case ".git", ".solomon", ".cache", ".local", "node_modules", ".venv", "venv":
		return true
	}
	return false
}
