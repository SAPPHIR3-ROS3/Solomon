package staging

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

const shellMarker = "shell"

type RestoreResult struct {
	FilesWritten int
	FilesRemoved int
	Warnings     []string
}

func (s *Store) Restore(contains func(seq int, branch *string) bool, projRoot string) (RestoreResult, error) {
	var res RestoreResult
	if s == nil {
		return res, nil
	}
	projRoot, err := filepath.Abs(projRoot)
	if err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "checkpoint restore project root failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return res, err
	}
	type fileState struct {
		exists  bool
		content []byte
		mode    os.FileMode
	}
	states := make(map[string]fileState)
	for path, bl := range s.Baselines {
		if bl.Missing {
			states[path] = fileState{exists: false}
			continue
		}
		data, err := s.readBlob(bl.Blob)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("baseline %s: %v", path, err))
			continue
		}
		states[path] = fileState{exists: true, content: data, mode: bl.Mode}
	}
	aliases := make(map[string]string)
	for p := range states {
		aliases[p] = p
	}
	resolve := func(p string) string {
		for {
			next, ok := aliases[p]
			if !ok || next == p {
				return p
			}
			p = next
		}
	}
	unrecorded := false
	for i, op := range s.Ops {
		s.Ops[i].Hidden = !op.Base && !contains(op.CpSeq, op.Branch)
		if op.Kind == shellMarker {
			unrecorded = unrecorded || s.Ops[i].Hidden && !op.Hidden
			continue
		}
		if s.Ops[i].Hidden {
			continue
		}
		switch op.Kind {
		case "delete":
			key := resolve(op.Path)
			states[key] = fileState{exists: false}
		case "rename":
			src := resolve(op.Path)
			dst := filepath.Clean(op.RenameTo)
			st, ok := states[src]
			if !ok {
				st = fileState{exists: false}
			}
			delete(states, src)
			states[dst] = st
			aliases[op.Path] = dst
			aliases[src] = dst
		case "create", "write", "patch":
			key := resolve(op.Path)
			data, err := s.readBlob(op.Blob)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("op %s cp%d: %v", op.Kind, op.CpSeq, err))
				continue
			}
			states[key] = fileState{exists: true, content: data, mode: op.Mode}
		}
	}
	touched := make(map[string]struct{})
	for p := range s.Baselines {
		touched[resolve(p)] = struct{}{}
	}
	for _, op := range s.Ops {
		if op.Kind == shellMarker {
			continue
		}
		touched[resolve(op.Path)] = struct{}{}
		if op.RenameTo != "" && op.RenameTo != "." {
			touched[filepath.Clean(op.RenameTo)] = struct{}{}
		}
	}
	for path := range touched {
		want, ok := states[path]
		if !ok {
			want = fileState{exists: false}
		}
		if !stringsHasPrefix(path, projRoot) {
			res.Warnings = append(res.Warnings, fmt.Sprintf("skip path outside project: %s", path))
			continue
		}
		if want.exists {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				res.Warnings = append(res.Warnings, err.Error())
				continue
			}
			if want.mode == 0 {
				want.mode = 0o600
			}
			if err := os.WriteFile(path, want.content, want.mode); err != nil {
				res.Warnings = append(res.Warnings, err.Error())
				continue
			}
			res.FilesWritten++
		} else {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				res.Warnings = append(res.Warnings, err.Error())
				continue
			}
			res.FilesRemoved++
		}
	}
	if unrecorded {
		res.Warnings = append(res.Warnings, "some shell commands may not have been undone completely; check the files they changed.")
	}
	for _, w := range res.Warnings {
		logging.Log(logging.WARNING_LOG_LEVEL, "checkpoint restore warning", logging.LogOptions{Params: map[string]any{"warning": w}})
	}
	if res.FilesWritten > 0 || res.FilesRemoved > 0 {
		logging.Log(logging.INFO_LOG_LEVEL, "checkpoint restore complete", logging.LogOptions{Params: map[string]any{"written": res.FilesWritten, "removed": res.FilesRemoved}})
	}
	return res, s.Save()
}

func stringsHasPrefix(path, root string) bool {
	path = filepath.Clean(path)
	root = filepath.Clean(root)
	if path == root {
		return true
	}
	sep := string(filepath.Separator)
	return len(path) > len(root) && path[:len(root)] == root && path[len(root)] == sep[0]
}
