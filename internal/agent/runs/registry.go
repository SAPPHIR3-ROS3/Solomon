package runs

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/portrelay"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooloutput"
)

const (
	MaxBackground = 4
	keptEnded     = 32
	lockRenewal   = 3 * time.Minute
)

type chatKey struct{ project, chat string }

type Registry struct {
	mu      sync.Mutex
	chats   map[chatKey][]*Run
	changed chan struct{}
	closing int
}

var Default = &Registry{}

func (reg *Registry) Start(spec Spec, cancel context.CancelCauseFunc) (*Run, error) {
	id := strings.ToLower(rand.Text()[:8])
	path, err := tooloutput.ChatFilePath(spec.ProjectID, spec.ChatID, "run-"+id+".log")
	if err != nil {
		return nil, err
	}
	run := &Run{
		Spec: spec, ID: id, Agent: runAgent(id, spec), Started: time.Now(), registry: reg, cancel: cancel, done: make(chan struct{}),
		background: spec.Background, outcome: Outcome{Status: StatusRunning}, record: strings.TrimSuffix(path, ".log") + ".json",
	}
	reg.mu.Lock()
	defer reg.mu.Unlock()
	if reg.closing > 0 {
		return nil, ErrShutdown
	}
	if spec.Background && reg.backgroundLocked(run) >= MaxBackground {
		return nil, fmt.Errorf("this chat already has %d %s runs in the background; wait for one or stop it with activeRuns", MaxBackground, spec.Kind)
	}
	if run.Log, err = openLog(path, MaxLogBytes); err != nil {
		return nil, fmt.Errorf("open the run log: %w", err)
	}
	if spec.Background {
		run.save()
	}
	if reg.chats == nil {
		reg.chats = map[chatKey][]*Run{}
	}
	key := chatKey{spec.ProjectID, spec.ChatID}
	reg.chats[key] = append(reg.chats[key], run)
	ctx, stop := context.WithCancel(context.Background())
	run.stopLock = stop
	go run.renewLocks(ctx)
	return run, nil
}

func (reg *Registry) backgroundLocked(run *Run) int {
	count := 0
	for _, other := range reg.chats[chatKey{run.ProjectID, run.ChatID}] {
		if other.Kind == run.Kind && other.Background() && other.Outcome().Status == StatusRunning {
			count++
		}
	}
	return count
}

func (r *Run) renewLocks(ctx context.Context) {
	ticker := time.NewTicker(lockRenewal)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := filelocks.Renew(r.Agent); err != nil {
				logging.Diagnostic("run file lock renewal failed", map[string]any{"error": err.Error()})
			}
		}
	}
}

func (r *Run) Promote() bool {
	reg := r.registry
	reg.mu.Lock()
	defer reg.mu.Unlock()
	if r.Outcome().Status != StatusRunning || reg.backgroundLocked(r) >= MaxBackground {
		return false
	}
	r.mu.Lock()
	r.background = true
	r.mu.Unlock()
	r.save()
	return true
}

func (reg *Registry) Changed() <-chan struct{} {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	if reg.changed == nil {
		reg.changed = make(chan struct{})
	}
	return reg.changed
}

func (r *Run) Finish(outcome Outcome) {
	reg := r.registry
	r.stopLock()
	reg.mu.Lock()
	r.mu.Lock()
	r.outcome, r.ended, r.calls = outcome, time.Now(), nil
	background := r.background
	r.mu.Unlock()
	r.Log.Close()
	key := chatKey{r.ProjectID, r.ChatID}
	if !background {
		r.forget()
		reg.chats[key] = slices.DeleteFunc(reg.chats[key], func(other *Run) bool { return other == r })
	} else {
		r.save()
	}
	reg.pruneLocked(key)
	if reg.changed != nil {
		close(reg.changed)
		reg.changed = nil
	}
	reg.mu.Unlock()
	close(r.done)
}

func (reg *Registry) pruneLocked(key chatKey) {
	ended := 0
	for _, run := range slices.Backward(reg.chats[key]) {
		if run.Outcome().Status != StatusRunning {
			ended++
		}
	}
	reg.chats[key] = slices.DeleteFunc(reg.chats[key], func(run *Run) bool {
		if ended <= keptEnded || run.Outcome().Status == StatusRunning || run.Kind == Shell && !run.wasTold() {
			return false
		}
		ended--
		run.forget()
		return true
	})
	if len(reg.chats[key]) == 0 {
		delete(reg.chats, key)
	}
}

func (reg *Registry) List(project, chat string, agent filelocks.Agent) []*Run {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	var visible []*Run
	for _, run := range reg.chats[chatKey{project, chat}] {
		if run.visibleTo(agent) && run.Agent.ID != agent.ID {
			visible = append(visible, run)
		}
	}
	return visible
}

func (reg *Registry) Find(project, chat, id string, agent filelocks.Agent) (*Run, error) {
	for _, run := range reg.List(project, chat, agent) {
		if run.ID == id {
			return run, nil
		}
	}
	return nil, fmt.Errorf("run %q is not one of your runs in this chat; activeRuns with action status lists them", id)
}

func (reg *Registry) Status(id string) string {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	for _, runs := range reg.chats {
		for _, run := range runs {
			if run.ID == id {
				return run.Outcome().Status
			}
		}
	}
	return ""
}

func (reg *Registry) Routes(project, chat string) []portrelay.Route {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	var routes []portrelay.Route
	for _, run := range reg.chats[chatKey{project, chat}] {
		if run.Outcome().Status == StatusRunning {
			routes = append(routes, run.Server.Routes()...)
		}
	}
	return routes
}

func (reg *Registry) RenameChat(project, from, to string) {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	source := chatKey{project, from}
	moving := reg.chats[source]
	if from == to || len(moving) == 0 {
		return
	}
	for _, run := range moving {
		run.ChatID = to
	}
	delete(reg.chats, source)
	target := chatKey{project, to}
	reg.chats[target] = append(reg.chats[target], moving...)
}

func (reg *Registry) Stop(ctx context.Context, cause error, match func(*Run) bool) error {
	reg.mu.Lock()
	var stopping []*Run
	for _, runs := range reg.chats {
		for _, run := range runs {
			if run.Outcome().Status == StatusRunning && match(run) {
				stopping = append(stopping, run)
			}
		}
	}
	reg.mu.Unlock()
	for _, run := range stopping {
		run.Stop(cause)
	}
	var failures []error
	for _, run := range stopping {
		select {
		case <-run.done:
		case <-ctx.Done():
			failures = append(failures, fmt.Errorf("run %s did not stop: %w", run.ID, ctx.Err()))
		}
	}
	return errors.Join(failures...)
}

func (reg *Registry) StopChat(ctx context.Context, project, chat string, kinds ...Kind) error {
	return reg.Stop(ctx, ErrChatStopped, func(run *Run) bool {
		return run.ProjectID == project && run.ChatID == chat && (len(kinds) == 0 || slices.Contains(kinds, run.Kind))
	})
}

func (reg *Registry) StopOwned(ctx context.Context, owner filelocks.Agent, kind Kind) error {
	return reg.Stop(ctx, ErrTurnEnded, func(run *Run) bool { return run.owner().ID == owner.ID && run.Kind == kind })
}

func (reg *Registry) Close(ctx context.Context) error {
	reg.mu.Lock()
	reg.closing++
	reg.mu.Unlock()
	defer func() {
		reg.mu.Lock()
		reg.closing--
		reg.mu.Unlock()
	}()
	return reg.Stop(ctx, ErrShutdown, func(*Run) bool { return true })
}

func (reg *Registry) Adopt(from, to filelocks.Agent) {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	for _, runs := range reg.chats {
		for _, run := range runs {
			run.mu.Lock()
			if run.Owner.ID == from.ID {
				run.Owner = to
			}
			run.mu.Unlock()
		}
	}
}

func (r *Run) owner() filelocks.Agent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Owner
}
