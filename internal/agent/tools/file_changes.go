package tools

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/shellscope"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/fifolock"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/filechanges"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/gitrun"
	"github.com/gofrs/flock"
)

// Solomon edits and the shell commands that may write share this lock,
// including calls from chats where rendering is disabled. Read-only commands
// skip it. changeOwners separates tools that overlap past fileChangeLockWait.
var fileChangeQueue fifolock.Mutex

func WithFileChangeTracking(ctx context.Context, env *Env, run func() (any, error)) (any, error) {
	if env == nil || env.ProjRoot == "" {
		return run()
	}
	return WithFileChangeTrackingPaths(ctx, env, nil, run)
}

// fileChangeLockWait bounds how long a tool waits for exclusive tracking. The
// lock is held for the whole tool, so a long shell command (a test suite, a
// sleep while subagents work) would otherwise stall every other chat and
// subagent until it ends. Past the wait the tool runs alongside it. Edits to
// the same file stay exclusive through lockFiles.
var fileChangeLockWait = 3 * time.Second

// lockFileChanges serializes Solomon writers across chats, project roots
// (absolute targets may overlap) and processes, for at most fileChangeLockWait.
func lockFileChanges(ctx context.Context) (func(), error) {
	wait, cancel := context.WithTimeout(ctx, fileChangeLockWait)
	defer cancel()
	if err := fileChangeQueue.Lock(wait); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return func() {}, nil
	}
	lock := flock.New(filepath.Join(os.TempDir(), fmt.Sprintf("solomon-file-changes-%x.lock", sha256.Sum256([]byte(os.Getenv("USER"))))))
	ok, err := lock.TryLockContext(wait, 25*time.Millisecond)
	if ctx.Err() != nil {
		fileChangeQueue.Unlock()
		return nil, ctx.Err()
	}
	if err != nil || !ok {
		// Another Solomon process holds it: keep only this process's queue.
		return fileChangeQueue.Unlock, nil
	}
	return func() {
		_ = lock.Unlock()
		fileChangeQueue.Unlock()
	}, nil
}

func WithFileChangeTrackingPaths(ctx context.Context, env *Env, paths []string, run func() (any, error)) (any, error) {
	return trackFileChanges(ctx, env, changeScope{paths: paths, exact: len(paths) > 0}, run)
}

func WithShellChangeTracking(ctx context.Context, env *Env, command string, run func() (any, error)) (any, error) {
	if env == nil || env.ProjRoot == "" {
		return run()
	}
	switch scope := shellscope.Analyze(env.ProjRoot, command); {
	case scope.ReadOnly():
		return run()
	case scope.Unknown:
		return trackFileChanges(ctx, env, changeScope{paths: ShellFileChangePaths(env.ProjRoot, command)}, run)
	default:
		return trackFileChanges(ctx, env, changeScope{paths: scope.Paths, exact: true}, run)
	}
}

type changeScope struct {
	paths []string
	exact bool
}

func trackFileChanges(ctx context.Context, env *Env, scope changeScope, run func() (any, error)) (any, error) {
	if env == nil || env.ProjRoot == "" {
		return run()
	}
	var err error
	release, err := lockFileChanges(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	owner := claimChanges(env.ProjRoot, scope)
	defer owner.release()
	if env.RecordFileChanges == nil {
		return run()
	}
	var before *filechanges.Snapshot
	commitsOnly := scope.exact && len(scope.paths) == 0
	if !commitsOnly && (env.Cfg == nil || env.Cfg.FileChangesEnabled()) {
		before, err = filechanges.CapturePaths(env.ProjRoot, scope.paths)
		if err != nil && env.FileChangesError != nil {
			env.FileChangesError(err)
		}
		if before != nil {
			defer before.Close()
		}
	}
	headBefore := changeHead(ctx, env.ProjRoot)
	result, runErr := run()
	var changes []filechanges.Change
	if before != nil {
		after, captureErr := before.CaptureAfter(scope.paths)
		if captureErr != nil {
			if env.FileChangesError != nil {
				env.FileChangesError(captureErr)
			}
		} else {
			defer after.Close()
			changes, err = filechanges.Compare(before, after)
			if err != nil && env.FileChangesError != nil {
				env.FileChangesError(err)
			}
			if !scope.exact {
				changes = owner.withoutOthers(env.ProjRoot, changes, scope.paths)
			}
		}
	}
	// Finishing bookkeeping must also run after a cancelled shell command.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	var committed []filechanges.Commit
	headAfter := changeHead(ctx, env.ProjRoot)
	if headAfter != "" && headAfter != headBefore && isToolCommit(ctx, env.ProjRoot, headAfter) {
		args := []string{"diff-tree", "--no-commit-id", "--relative", "--name-only", "-r", "-z", "--root", headAfter}
		if headBefore != "" {
			args = []string{"diff", "--no-ext-diff", "--no-textconv", "--relative", "--name-only", "-z", headBefore, headAfter, "--", "."}
		}
		if out, err := gitrun.Read(ctx, env.ProjRoot, args...).Output(); err == nil {
			for _, name := range strings.Split(string(out), "\x00") {
				if name != "" {
					committed = append(committed, committedChange(ctx, env.ProjRoot, headBefore, headAfter, name))
				}
			}
		}
	}
	env.RecordFileChanges(changes, committed)
	return result, runErr
}
func changeHead(ctx context.Context, root string) string {
	out, err := gitrun.Read(ctx, root, "rev-parse", "--verify", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func committedChange(ctx context.Context, root, before, after, name string) filechanges.Commit {
	args := []string{"diff", "--no-ext-diff", "--no-textconv", "--unified=0", before, after, "--", name}
	if before == "" {
		args = []string{"show", "--format=", "--root", "--no-ext-diff", "--no-textconv", "--unified=0", after, "--", name}
	}
	patch, _ := gitrun.Read(ctx, root, args...).Output()
	prefix, _ := gitrun.Read(ctx, root, "rev-parse", "--show-prefix").Output()
	committed, commitErr := gitrun.Read(ctx, root, "show", after+":"+strings.TrimSpace(string(prefix))+name).Output()
	current, currentErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	clean := commitErr == nil && currentErr == nil && bytes.Equal(committed, current)
	if commitErr != nil && os.IsNotExist(currentErr) {
		clean = true
	}
	return filechanges.Commit{Name: name, Lines: filechanges.ParsePatch(name, patch).Lines, Clean: clean}
}

// A checkout/reset also changes HEAD, but is not a commit made by this chat.
func isToolCommit(ctx context.Context, root, head string) bool {
	out, err := gitrun.Read(ctx, root, "reflog", "show", "-1", "--format=%H%x00%gs", "HEAD").Output()
	if err != nil {
		return false
	}
	oid, action, ok := strings.Cut(strings.TrimSpace(string(out)), "\x00")
	return ok && oid == head && (strings.HasPrefix(action, "commit:") || strings.HasPrefix(action, "commit ("))
}
