package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/session"
)

func (q *languageQuery) apply(ctx context.Context, operations []session.Operation) error {
	var err error
	for i, operation := range operations {
		if operations[i].Path, err = checkedMutationPath(q.env, operation.Path); err != nil {
			return err
		}
		if operation.Destination != "" {
			if operations[i].Destination, err = checkedMutationPath(q.env, operation.Destination); err != nil {
				return err
			}
		}
	}
	paths := session.Plan{Operations: operations}.Paths()
	for _, path := range paths {
		if pathInside(path, q.root) {
			path = relPathOrDot(q.root, path)
		}
		q.files = append(q.files, path)
	}
	if !q.args.Apply || len(paths) == 0 {
		return nil
	}
	_, err = WithFileChangeTrackingPaths(ctx, q.env, paths, func() (any, error) {
		return nil, applyWorkspaceEdit(q.env, operations)
	})
	q.applied = err == nil
	return err
}

func applyWorkspaceEdit(env *Env, operations []session.Operation) error {
	touched := map[string]bool{}
	for _, operation := range operations {
		if !touched[operation.Path] {
			if err := operation.Check(); err != nil {
				return err
			}
		}
		touched[operation.Path] = true
		if operation.Destination != "" {
			touched[operation.Destination] = true
		}
	}
	for path := range touched {
		stageBeforeEdit(env, path)
	}
	var undo []func() error
	for _, operation := range operations {
		revert, err := performOperation(operation)
		if revert != nil {
			undo = append(undo, revert)
		}
		if err != nil {
			failures := []error{err}
			for i := len(undo) - 1; i >= 0; i-- {
				if err := undo[i](); err != nil {
					failures = append(failures, fmt.Errorf("restore files: %w", err))
				}
			}
			return errors.Join(failures...)
		}
	}
	for _, operation := range operations {
		recordOperation(env, operation)
		stageProjectPath(env, operation.Path)
		if operation.Destination != "" {
			stageProjectPath(env, operation.Destination)
		}
	}
	return nil
}

func recordOperation(env *Env, operation session.Operation) {
	if env.CheckpointRecordEdit == nil {
		return
	}
	switch operation.Kind {
	case "edit":
		env.CheckpointRecordEdit("patch", operation.Path, "", []byte(operation.After))
	case "rename":
		env.CheckpointRecordEdit("rename", operation.Path, operation.Destination, []byte(operation.Before))
	case "delete":
		env.CheckpointRecordEdit("delete", operation.Path, "", nil)
	default:
		env.CheckpointRecordEdit(operation.Kind, operation.Path, "", []byte{})
	}
}

func performOperation(operation session.Operation) (func() error, error) {
	switch operation.Kind {
	case "create":
		if err := os.MkdirAll(filepath.Dir(operation.Path), 0o755); err != nil {
			return nil, err
		}
		file, err := os.OpenFile(operation.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return nil, err
		}
		return func() error { return os.Remove(operation.Path) }, file.Close()
	case "rename":
		if err := os.MkdirAll(filepath.Dir(operation.Destination), 0o755); err != nil {
			return nil, err
		}
		if err := os.Rename(operation.Path, operation.Destination); err != nil {
			return nil, err
		}
		return func() error { return os.Rename(operation.Destination, operation.Path) }, nil
	}
	info, err := os.Stat(operation.Path)
	if err != nil {
		return nil, err
	}
	restore := func() error { return os.WriteFile(operation.Path, []byte(operation.Before), info.Mode().Perm()) }
	if operation.Kind == "delete" {
		if err := os.Remove(operation.Path); err != nil {
			return nil, err
		}
		return restore, nil
	}
	return restore, os.WriteFile(operation.Path, []byte(operation.After), info.Mode().Perm())
}
