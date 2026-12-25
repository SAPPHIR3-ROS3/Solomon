package filelocks

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/shellscope"
)

const (
	lockLifetime = 15 * time.Minute
	useLifetime  = 10 * time.Minute
	pollInterval = 250 * time.Millisecond
)

type Agent struct {
	ID        string
	Name      string
	Ancestors []string
}

type Lock struct {
	Path      string    `json:"path"`
	AgentID   string    `json:"agent_id"`
	Agent     string    `json:"agent"`
	Intent    string    `json:"intent,omitempty"`
	Exclusive bool      `json:"exclusive"`
	PID       int       `json:"pid"`
	Process   string    `json:"process"`
	Since     time.Time `json:"since"`
	Expires   time.Time `json:"expires"`
}

type Conflict struct {
	Locks []Lock
}

func (c *Conflict) Error() string {
	return "locked by another agent: " + Describe(c.Locks) + ". Work on other files, or wait with sdk.LockFiles and waitSeconds"
}

func Describe(locks []Lock) string {
	var parts []string
	for _, lock := range locks {
		state := "edited"
		if lock.Exclusive {
			state = "locked"
		}
		text := fmt.Sprintf("%s %s by %q since %s", lock.Path, state, lock.Agent, lock.Since.Local().Format("15:04:05"))
		if lock.Intent != "" {
			text += fmt.Sprintf(" (%s)", lock.Intent)
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, "; ")
}

func Acquire(ctx context.Context, agent Agent, paths []string, intent string, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		err := acquire(agent, paths, intent)
		var conflict *Conflict
		if !errors.As(err, &conflict) || !time.Now().Before(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pollInterval):
		}
	}
}

func acquire(agent Agent, paths []string, intent string) error {
	return update(func(locks []Lock) ([]Lock, error) {
		if held := blocking(locks, agent, paths); len(held) > 0 {
			return nil, &Conflict{Locks: held}
		}
		for _, path := range paths {
			locks = put(locks, agent, path, intent, true)
		}
		return locks, nil
	})
}

func Check(agent Agent, paths []string) error {
	locks, err := read()
	if err != nil {
		return err
	}
	if held := blocking(locks, agent, paths); len(held) > 0 {
		return &Conflict{Locks: held}
	}
	return nil
}

func Use(agent Agent, paths []string) ([]Lock, error) {
	var others []Lock
	err := update(func(locks []Lock) ([]Lock, error) {
		others = usedByOthers(locks, agent, paths)
		for i := range locks {
			if locks[i].AgentID == agent.ID && locks[i].Exclusive && overlaps(locks[i].Path, paths) {
				locks[i].Expires = time.Now().Add(lockLifetime)
			}
		}
		for _, path := range paths {
			locks = put(locks, agent, path, "", false)
		}
		return locks, nil
	})
	return others, err
}

func UsedByOthers(agent Agent, paths []string) ([]Lock, error) {
	locks, err := read()
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		if slices.ContainsFunc(locks, func(lock Lock) bool {
			return lock.Exclusive && lock.AgentID == agent.ID && shellscope.Inside(path, lock.Path)
		}) {
			continue
		}
		if others := usedByOthers(locks, agent, []string{path}); len(others) > 0 {
			return others, nil
		}
	}
	return nil, nil
}

func Release(agent Agent, paths []string) (int, error) {
	released := 0
	locks, err := read()
	if err != nil || !slices.ContainsFunc(locks, func(lock Lock) bool { return lock.AgentID == agent.ID }) {
		return 0, err
	}
	err = update(func(locks []Lock) ([]Lock, error) {
		return slices.DeleteFunc(locks, func(lock Lock) bool {
			remove := lock.AgentID == agent.ID && (len(paths) == 0 || lock.Exclusive && slices.Contains(paths, lock.Path))
			if remove && lock.Exclusive {
				released++
			}
			return remove
		}), nil
	})
	return released, err
}

func Renew(agent Agent) error {
	return updateHeld(agent, func(locks []Lock) []Lock {
		now := time.Now()
		for i := range locks {
			if locks[i].AgentID != agent.ID {
				continue
			}
			lifetime := useLifetime
			if locks[i].Exclusive {
				lifetime = lockLifetime
			}
			locks[i].Expires = now.Add(lifetime)
		}
		return locks
	})
}

func Transfer(from, to Agent) error {
	return updateHeld(from, func(locks []Lock) []Lock {
		moving := slices.Clone(locks)
		locks = slices.DeleteFunc(locks, func(lock Lock) bool { return lock.AgentID == from.ID })
		for _, lock := range moving {
			if lock.AgentID != from.ID {
				continue
			}
			index := slices.IndexFunc(locks, func(other Lock) bool {
				return other.AgentID == to.ID && other.Path == lock.Path && other.Exclusive == lock.Exclusive
			})
			if index >= 0 {
				if lock.Expires.After(locks[index].Expires) {
					locks[index].Expires = lock.Expires
				}
				continue
			}
			lock.AgentID, lock.Agent = to.ID, to.Name
			locks = append(locks, lock)
		}
		return locks
	})
}

func updateHeld(agent Agent, change func([]Lock) []Lock) error {
	locks, err := read()
	if err != nil || !slices.ContainsFunc(locks, func(lock Lock) bool { return lock.AgentID == agent.ID }) {
		return err
	}
	return update(func(locks []Lock) ([]Lock, error) { return change(locks), nil })
}

func List(root string) ([]Lock, error) {
	locks, err := read()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(locks, func(lock Lock) bool { return !shellscope.Inside(lock.Path, root) }), nil
}

func put(locks []Lock, agent Agent, path, intent string, exclusive bool) []Lock {
	now := time.Now()
	lifetime := useLifetime
	if exclusive {
		lifetime = lockLifetime
	}
	index := slices.IndexFunc(locks, func(lock Lock) bool {
		return lock.Path == path && lock.AgentID == agent.ID && lock.Exclusive == exclusive
	})
	if index < 0 {
		locks = append(locks, Lock{Path: path, AgentID: agent.ID, Exclusive: exclusive, PID: processID, Process: processStart(), Since: now})
		index = len(locks) - 1
	}
	locks[index].Agent, locks[index].Intent, locks[index].Expires = agent.Name, intent, now.Add(lifetime)
	return locks
}

func blocking(locks []Lock, agent Agent, paths []string) []Lock {
	var held []Lock
	for _, lock := range locks {
		if lock.Exclusive && lock.AgentID != agent.ID && !slices.Contains(agent.Ancestors, lock.AgentID) && overlaps(lock.Path, paths) {
			held = append(held, lock)
		}
	}
	return held
}

func usedByOthers(locks []Lock, agent Agent, paths []string) []Lock {
	var others []Lock
	for _, lock := range locks {
		if !lock.Exclusive && lock.AgentID != agent.ID && !slices.Contains(agent.Ancestors, lock.AgentID) && slices.Contains(paths, lock.Path) {
			others = append(others, lock)
		}
	}
	return others
}

func overlaps(path string, paths []string) bool {
	return slices.ContainsFunc(paths, func(other string) bool {
		return shellscope.Inside(path, other) || shellscope.Inside(other, path)
	})
}
