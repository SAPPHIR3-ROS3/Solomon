package filelocks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/processidentity"
	"github.com/gofrs/flock"
)

const storeWait = 5 * time.Second

var (
	processID    = os.Getpid()
	processStart = sync.OnceValue(func() string { return processidentity.Read(processID) })
)

func storePath() (string, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "run", "file-locks.json"), nil
}

func update(change func([]Lock) ([]Lock, error)) error {
	path, err := storePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), storeWait)
	defer cancel()
	guard := flock.New(path + ".lock")
	if ok, err := guard.TryLockContext(ctx, 2*time.Millisecond); err != nil || !ok {
		return fmt.Errorf("file lock registry is busy: %w", errors.Join(err, ctx.Err()))
	}
	defer guard.Unlock()
	locks, err := load(path)
	if err != nil {
		return err
	}
	locks, err = change(locks)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(locks, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func read() ([]Lock, error) {
	var locks []Lock
	path, err := storePath()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), storeWait)
	defer cancel()
	guard := flock.New(path + ".lock")
	if ok, err := guard.TryRLockContext(ctx, 2*time.Millisecond); err != nil || !ok {
		return nil, fmt.Errorf("file lock registry is busy: %w", errors.Join(err, ctx.Err()))
	}
	defer guard.Unlock()
	locks, err = load(path)
	return locks, err
}

func load(path string) ([]Lock, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var locks []Lock
	if json.Unmarshal(data, &locks) != nil {
		return nil, nil
	}
	now, running := time.Now(), map[int]string{}
	return slices.DeleteFunc(locks, func(lock Lock) bool {
		if now.After(lock.Expires) {
			return true
		}
		if lock.PID == processID && lock.Process == processStart() {
			return false
		}
		identity, known := running[lock.PID]
		if !known {
			identity = processidentity.Read(lock.PID)
			running[lock.PID] = identity
		}
		return identity == "" || identity != lock.Process
	}), nil
}
