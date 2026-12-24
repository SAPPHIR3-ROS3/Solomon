package tools

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/gofrs/flock"
)

const fileLockWait = 30 * time.Second

func withFileEdit(ctx context.Context, env *Env, paths []string, run func() (any, error)) (any, error) {
	release, err := lockFiles(ctx, paths)
	if err != nil {
		return nil, err
	}
	defer release()
	if err := checkFileLocks(env, paths); err != nil {
		return nil, err
	}
	result, err := WithFileChangeTrackingPaths(ctx, env, paths, run)
	if err == nil {
		noteFileUse(env, paths, result)
	}
	return result, err
}

func lockFiles(ctx context.Context, paths []string) (func(), error) {
	wait, cancel := context.WithTimeout(ctx, fileLockWait)
	defer cancel()
	var locks []*flock.Flock
	release := func() {
		for _, lock := range slices.Backward(locks) {
			_ = lock.Unlock()
		}
	}
	for _, name := range fileLockNames(paths) {
		lock := flock.New(name)
		ok, err := lock.TryLockContext(wait, 5*time.Millisecond)
		if ok {
			locks = append(locks, lock)
			continue
		}
		if ctx.Err() != nil {
			release()
			return nil, ctx.Err()
		}
		if wait.Err() != nil {
			release()
			return nil, fmt.Errorf("another agent is still changing %s; read the file again and retry", strings.Join(paths, ", "))
		}
		logging.Diagnostic("file edit lock unavailable", map[string]any{"error": fmt.Sprint(err)})
	}
	return release, nil
}

func fileLockNames(paths []string) []string {
	user := sha256.Sum256([]byte(os.Getenv("USER")))
	var names []string
	for _, path := range paths {
		slot := sha256.Sum256([]byte(strings.ToLower(resolvedPath(path))))[0]
		names = append(names, filepath.Join(os.TempDir(), fmt.Sprintf("solomon-file-edit-%x-%03d.lock", user[:8], slot)))
	}
	slices.Sort(names)
	return slices.Compact(names)
}
