package subagent

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
)

type runHandle struct {
	projectID, chatID string
	cancel            func()
	done              chan struct{}
}

type Registry struct {
	mu     sync.Mutex
	runs   map[string]*runHandle
	active *chatstore.ActiveSubagentsFile
}

func NewRegistry() *Registry {
	return &Registry{runs: make(map[string]*runHandle)}
}

func (reg *Registry) loadActiveFile() error {
	f, err := chatstore.ReadActiveSubagents()
	if err != nil {
		return err
	}
	reg.active = f
	return nil
}

func (reg *Registry) persistActive() error {
	if reg.active == nil {
		reg.active = &chatstore.ActiveSubagentsFile{}
	}
	return chatstore.WriteActiveSubagents(reg.active)
}

func (reg *Registry) IsRunning(id string) bool {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	_, ok := reg.runs[id]
	if ok {
		return true
	}
	if reg.active == nil {
		return false
	}
	for _, e := range reg.active.Agents {
		if e.ID == id && chatstore.SubSessionRunning(e.Status) {
			return true
		}
	}
	return false
}

func (reg *Registry) UpsertActiveEntry(e chatstore.ActiveSubagentEntry) error {
	// Serialize the read-modify-write so concurrent lifecycle transitions do not
	// race over activeSubagents.json or its temporary file.
	reg.mu.Lock()
	defer reg.mu.Unlock()

	if err := reg.loadActiveFile(); err != nil {
		return err
	}
	found := false
	for i := range reg.active.Agents {
		if reg.active.Agents[i].ID == e.ID {
			reg.active.Agents[i] = e
			found = true
			break
		}
	}
	if !found {
		reg.active.Agents = append(reg.active.Agents, e)
	}
	return reg.persistActive()
}

func (reg *Registry) RemoveActiveEntry(id string) error {
	reg.mu.Lock()
	defer reg.mu.Unlock()

	return reg.removeActiveEntryLocked(id)
}

func (reg *Registry) removeActiveEntryLocked(id string) error {
	if err := reg.loadActiveFile(); err != nil {
		return err
	}
	out := reg.active.Agents[:0]
	for _, e := range reg.active.Agents {
		if e.ID != id {
			out = append(out, e)
		}
	}
	reg.active.Agents = out
	return reg.persistActive()
}

func (reg *Registry) RegisterRun(ctx context.Context, sess *chatstore.SubSession, cancel func()) error {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, running := reg.runs[sess.ID]; running {
		return fmt.Errorf("subchat %s is running; use /subagent stop first", sess.ID)
	}
	h := &runHandle{projectID: sess.ProjectHex, chatID: sess.ParentChatID, cancel: cancel, done: make(chan struct{})}
	reg.runs[sess.ID] = h
	return nil
}

func (reg *Registry) StopChat(ctx context.Context, projectID, chatID string) error {
	reg.mu.Lock()
	var runs []*runHandle
	for _, h := range reg.runs {
		if h.projectID == projectID && h.chatID == chatID {
			h.cancel()
			runs = append(runs, h)
		}
	}
	reg.mu.Unlock()
	for _, h := range runs {
		select {
		case <-h.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (reg *Registry) FinishRun(id string) {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	_ = reg.removeActiveEntryLocked(id)
	if h, ok := reg.runs[id]; ok {
		close(h.done)
		delete(reg.runs, id)
	}
}

func (reg *Registry) Wait(ctx context.Context, id string) error {
	reg.mu.Lock()
	h, ok := reg.runs[id]
	reg.mu.Unlock()
	if !ok {
		return nil
	}
	select {
	case <-h.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (reg *Registry) CancelAndWait(id string, timeout time.Duration) error {
	reg.mu.Lock()
	h, ok := reg.runs[id]
	reg.mu.Unlock()
	if !ok {
		return nil
	}
	if h.cancel != nil {
		h.cancel()
	}
	if timeout <= 0 {
		<-h.done
		return nil
	}
	select {
	case <-h.done:
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("subagent %s did not stop within %s", id, timeout)
	}
}

func (reg *Registry) ReconcileOnStartup() {
	reg.mu.Lock()
	defer reg.mu.Unlock()

	f, err := chatstore.ReadActiveSubagents()
	if err != nil || f == nil {
		return
	}
	changed := false
	for i, e := range f.Agents {
		if e.Status != chatstore.SubStatusRunning {
			continue
		}
		if _, live := reg.runs[e.ID]; live {
			continue
		}
		f.Agents[i].Status = chatstore.SubStatusPaused
		if sess, sessErr := chatstore.FindSubSessionByID(e.ProjectHex, e.ID); sessErr == nil && chatstore.SubSessionRunning(sess.Status) {
			sess.Status = chatstore.SubStatusPaused
			_ = chatstore.WriteSubSession(e.ProjectHex, sess)
		}
		changed = true
	}
	if changed {
		_ = chatstore.WriteActiveSubagents(f)
	}
}
