package tools

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/shellscope"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/filechanges"
)

const (
	shellUndoFiles = 1000
	shellUndoBytes = 64 << 20
)

type shellFile struct {
	content []byte
	mode    fs.FileMode
}

type shellFiles struct {
	root       string
	targets    []string
	found      map[string]shellFile
	size       int
	incomplete bool
}

func readShellFiles(root string, targets []string) *shellFiles {
	files := &shellFiles{root: root, targets: targets, found: map[string]shellFile{}}
	for _, target := range targets {
		_ = filepath.WalkDir(target, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				files.incomplete = files.incomplete || !os.IsNotExist(err)
				return nil
			}
			if entry.IsDir() {
				if entry.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if !files.add(path, entry) {
				files.incomplete = true
				return filepath.SkipAll
			}
			return nil
		})
	}
	return files
}

func (f *shellFiles) add(path string, entry fs.DirEntry) bool {
	if _, known := f.found[path]; known {
		return true
	}
	info, err := entry.Info()
	if err != nil || !info.Mode().IsRegular() {
		f.incomplete = true
		return true
	}
	if len(f.found) >= shellUndoFiles || int64(f.size)+info.Size() > shellUndoBytes {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		f.incomplete = true
		return true
	}
	f.size += len(data)
	f.found[path] = shellFile{content: data, mode: info.Mode().Perm()}
	return true
}

func shellUndoTargets(root, command string, scope shellscope.Scope) (targets []string, wholeProject bool) {
	named := ShellFileChangePaths(root, command)
	wholeProject = len(named) == 0 || slices.Contains(named, root)
	for _, path := range append(slices.Clone(scope.Paths), named...) {
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		path = filepath.Clean(path)
		if rel, err := filepath.Rel(root, path); err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		if !slices.Contains(targets, path) {
			targets = append(targets, path)
		}
	}
	return targets, wholeProject
}

func withShellCheckpoint(env *Env, command string, scope shellscope.Scope, run func(*Env) (any, error)) (any, error) {
	if env == nil || env.ProjRoot == "" || env.CheckpointRecordEdit == nil || env.CheckpointBaseline == nil || scope.ReadOnly() {
		return run(env)
	}
	root, err := filepath.Abs(env.ProjRoot)
	if err != nil {
		return run(env)
	}
	targets, wholeProject := shellUndoTargets(root, command, scope)
	before := readShellFiles(root, targets)
	tracked := false
	var changed []string
	own := *env
	if record := env.RecordFileChanges; record != nil {
		own.RecordFileChanges = func(changes []filechanges.Change, committed []filechanges.Commit) {
			tracked = env.Cfg == nil || env.Cfg.FileChangesEnabled()
			for _, change := range changes {
				path := filepath.FromSlash(change.Name)
				if !filepath.IsAbs(path) {
					path = filepath.Join(root, path)
				}
				changed = append(changed, path)
			}
			record(changes, committed)
		}
	}
	result, runErr := run(&own)
	recorded, incomplete := before.record(env)
	if scope.Unknown {
		incomplete = incomplete || !tracked || !wholeProject || slices.ContainsFunc(changed, func(path string) bool { return !recorded[path] })
	}
	if incomplete {
		env.CheckpointRecordEdit("shell", root, "", nil)
	}
	return result, runErr
}

func (f *shellFiles) record(env *Env) (map[string]bool, bool) {
	after := readShellFiles(f.root, f.targets)
	recorded := map[string]bool{}
	for path, old := range f.found {
		now, exists := after.found[path]
		if exists && bytes.Equal(old.content, now.content) {
			continue
		}
		if !exists && after.incomplete {
			if _, err := os.Lstat(path); err == nil {
				continue
			}
		}
		recorded[path] = true
		env.CheckpointBaseline(path, old.content, old.mode)
		if exists {
			env.CheckpointRecordEdit("write", path, "", now.content)
		} else {
			env.CheckpointRecordEdit("delete", path, "", nil)
		}
	}
	for path, now := range after.found {
		if _, existed := f.found[path]; existed || f.incomplete {
			continue
		}
		recorded[path] = true
		env.CheckpointBaseline(path, nil, 0)
		env.CheckpointRecordEdit("create", path, "", now.content)
	}
	return recorded, f.incomplete || after.incomplete
}
