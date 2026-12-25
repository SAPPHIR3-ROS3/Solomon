package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/shellscope"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

const (
	maxFileLockWait     = 60
	fileLockDescription = "Reserve files or folders while you change them, so other Solomon agents working on the same project leave them alone. Lock only what you are about to change, and unlock it as soon as you finish. A locked path refuses edits from other agents and tells them who holds it; your own subagents can still edit it. waitSeconds (0-60) waits for a path that another agent holds. ListFileLocks shows the locks and the files that running agents edited recently. Locks end with your turn, after 15 idle minutes, or when Solomon stops. They do not bind the user or other programs."
	fileLockSDK         = "LockFiles(paths []string, waitSeconds int, intent string) error; UnlockFiles(paths []string, intent string) error (no paths: all yours); ListFileLocks(intent string) ([]FileLock, error); FileLock{Path, Agent, Intent string; Mine, Locked bool; Since, Expires string}"
)

type fileLockArgs struct {
	Action      string   `json:"action"`
	Paths       []string `json:"paths"`
	WaitSeconds int      `json:"waitSeconds"`
	Intent      string   `json:"intent"`
}

type fileLockEntry struct {
	Path    string `json:"path"`
	Agent   string `json:"agent"`
	Intent  string `json:"intent,omitempty"`
	Mine    bool   `json:"mine"`
	Locked  bool   `json:"locked"`
	Since   string `json:"since"`
	Expires string `json:"expires"`
}

func execFileLock(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	var args fileLockArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.Intent) == "" {
		return nil, fmt.Errorf("intent must be a non-empty brief phrase")
	}
	if env.Agent.ID == "" {
		return nil, fmt.Errorf("fileLock is not available in this session")
	}
	root := resolvedPath(env.ProjRoot)
	paths := make([]string, 0, len(args.Paths))
	for _, path := range args.Paths {
		absolute, err := checkedMutationPath(env, path)
		if err != nil {
			return nil, err
		}
		if absolute = resolvedPath(absolute); shellscope.Inside(root, absolute) {
			return nil, fmt.Errorf("fileLock: %s contains the whole project; lock the files or folders you change", path)
		}
		paths = append(paths, absolute)
	}
	switch args.Action {
	case "lock":
		if len(paths) == 0 {
			return nil, fmt.Errorf("fileLock: paths are required")
		}
		if args.WaitSeconds < 0 || args.WaitSeconds > maxFileLockWait {
			return nil, fmt.Errorf("fileLock: waitSeconds must be between 0 and %d", maxFileLockWait)
		}
		if err := filelocks.Acquire(ctx, env.Agent, paths, args.Intent, time.Duration(args.WaitSeconds)*time.Second); err != nil {
			return nil, err
		}
		settled, err := lockFiles(ctx, paths)
		if err != nil {
			return nil, err
		}
		settled()
		return map[string]any{"ok": true, "locked": args.Paths}, nil
	case "unlock":
		released, err := releaseHeldLocks(env, paths)
		return map[string]any{"ok": err == nil, "released": released}, err
	case "list":
		locks, err := filelocks.List(root)
		if err != nil {
			return nil, err
		}
		entries := make([]fileLockEntry, 0, len(locks))
		for _, lock := range locks {
			entries = append(entries, fileLockEntry{
				Path: relPathOrDot(root, lock.Path), Agent: lock.Agent, Intent: lock.Intent, Mine: lock.AgentID == env.Agent.ID || lock.AgentID == env.Launcher.ID, Locked: lock.Exclusive,
				Since: lock.Since.UTC().Format(time.RFC3339), Expires: lock.Expires.UTC().Format(time.RFC3339),
			})
		}
		return map[string]any{"locks": entries}, nil
	}
	return nil, fmt.Errorf("fileLock: action must be lock, unlock or list")
}

func releaseHeldLocks(env *Env, paths []string) (int, error) {
	released, err := filelocks.Release(env.Agent, paths)
	if err != nil || env.Launcher.ID == "" || len(paths) == 0 && env.InBackground != nil && env.InBackground() {
		return released, err
	}
	inherited, err := filelocks.Release(env.Launcher, paths)
	return released + inherited, err
}

func resolvedPaths(paths []string) []string {
	out := make([]string, len(paths))
	for i, path := range paths {
		out[i] = resolvedPath(path)
	}
	return out
}

func checkFileLocks(env *Env, paths []string) error {
	if env == nil || env.Agent.ID == "" || len(paths) == 0 {
		return nil
	}
	err := filelocks.Check(env.Agent, resolvedPaths(paths))
	if err != nil && !errors.As(err, new(*filelocks.Conflict)) {
		logFileLockError(err)
		return nil
	}
	return err
}

func checkFileReplacement(env *Env, path string) error {
	if env == nil || env.Agent.ID == "" {
		return nil
	}
	if _, err := os.Lstat(path); err != nil {
		return nil
	}
	others, err := filelocks.UsedByOthers(env.Agent, []string{resolvedPath(path)})
	if err != nil {
		logFileLockError(err)
		return nil
	}
	if len(others) == 0 {
		return nil
	}
	return fmt.Errorf("another agent is working on this file: %s. Read it again and replace only the text you need, or take it with sdk.LockFiles first", filelocks.Describe(others))
}

func noteFileUse(env *Env, paths []string, result any) {
	if env == nil || env.Agent.ID == "" {
		return
	}
	var files []string
	for _, path := range resolvedPaths(paths) {
		if info, err := os.Stat(path); err != nil || !info.IsDir() {
			files = append(files, path)
		}
	}
	if len(files) == 0 {
		return
	}
	others, err := filelocks.Use(env.Agent, files)
	if err != nil {
		logFileLockError(err)
		return
	}
	if len(others) > 0 {
		addNotice(result, "Another agent is working on the same file: "+filelocks.Describe(others)+". Read it again before your next edit, and lock it with sdk.LockFiles for a longer change.")
	}
}

func noteLockedFiles(env *Env, result any) {
	if env == nil || env.Agent.ID == "" {
		return
	}
	root := resolvedPath(env.ProjRoot)
	err := filelocks.Check(env.Agent, []string{root})
	var conflict *filelocks.Conflict
	if errors.As(err, &conflict) {
		addNotice(result, "Other agents hold these paths, do not change them with commands: "+filelocks.Describe(conflict.Locks))
	} else if err != nil {
		logFileLockError(err)
	}
}

func addNotice(result any, notice string) {
	if values, ok := result.(map[string]any); ok {
		values["notice"] = notice
	}
}

func logFileLockError(err error) {
	logging.Diagnostic("file lock registry unavailable", map[string]any{"error": err.Error()})
}
