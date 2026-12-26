package runs

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/portrelay"
)

type Kind string

const (
	Orchestrate Kind = "orchestrate"
	Shell       Kind = "shell"
)

const (
	StatusRunning = "running"
	StatusDone    = "done"
	StatusFailed  = "failed"
	StatusStopped = "stopped"
)

var (
	ErrStoppedByAgent = errors.New("stopped with activeRuns")
	ErrTurnEnded      = errors.New("stopped because the turn ended")
	ErrChatStopped    = errors.New("stopped with the chat")
	ErrShutdown       = errors.New("stopped because Solomon closed")
)

type Spec struct {
	Kind       Kind
	ProjectID  string
	ChatID     string
	Intent     string
	Command    string
	Ports      []int
	Server     *portrelay.Server
	Owner      filelocks.Agent
	Background bool
	Timeout    time.Duration
}

type Outcome struct {
	Status string
	Reason string
	Exit   *int
}

type Run struct {
	Spec
	ID      string
	Agent   filelocks.Agent
	Started time.Time
	Log     *Log

	registry *Registry
	cancel   context.CancelCauseFunc
	done     chan struct{}
	stopLock context.CancelFunc
	record   string
	child    childProcess

	mu         sync.Mutex
	background bool
	waits      int
	waitStart  time.Time
	waited     time.Duration
	waitHooks  map[int]func(waiting bool)
	nextHook   int
	calls      []activeCall
	outcome    Outcome
	ended      time.Time
	told       bool
}

type activeCall struct {
	id, name, intent string
	started          time.Duration
}

type Info struct {
	RunID       string   `json:"runId"`
	Kind        Kind     `json:"kind"`
	Status      string   `json:"status"`
	Background  bool     `json:"background,omitempty"`
	Intent      string   `json:"intent,omitempty"`
	Command     string   `json:"command,omitempty"`
	Ports       []int    `json:"ports,omitempty"`
	StartedBy   string   `json:"startedBy,omitempty"`
	Seconds     int      `json:"seconds"`
	Running     []string `json:"runningCalls,omitempty"`
	ExitCode    *int     `json:"exitCode,omitempty"`
	Reason      string   `json:"reason,omitempty"`
	StartedAt   string   `json:"startedAt,omitempty"`
	TimeoutMins int      `json:"timeoutMinutes,omitempty"`
	Awaiting    bool     `json:"awaitingApproval,omitempty"`
}

func (r *Run) Background() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.background
}

func (r *Run) Done() <-chan struct{} { return r.done }

func (r *Run) Stop(cause error) { r.cancel(cause) }

func (r *Run) StopAndWait(ctx context.Context, cause error) error {
	r.cancel(cause)
	select {
	case <-r.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Run) BeginCall(id, name, intent string) {
	r.mu.Lock()
	r.calls = append(r.calls, activeCall{id: id, name: name, intent: intent, started: r.elapsedLocked(time.Now())})
	r.mu.Unlock()
}

func (r *Run) EndCall(id string) {
	r.mu.Lock()
	r.calls = slices.DeleteFunc(r.calls, func(call activeCall) bool { return call.id == id })
	r.mu.Unlock()
}

func (r *Run) RunningCalls() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	calls := make([]string, 0, len(r.calls))
	elapsed := r.elapsedLocked(time.Now())
	for _, call := range r.calls {
		calls = append(calls, call.name+": "+call.intent+" ("+(elapsed-call.started).Round(time.Second).String()+")")
	}
	return calls
}

func (r *Run) Outcome() Outcome {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.outcome
}

func (r *Run) RunningSince(started time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ended.IsZero() || r.ended.After(started)
}

func (r *Run) Info() Info {
	calls := r.RunningCalls()
	r.mu.Lock()
	defer r.mu.Unlock()
	end := r.ended
	if end.IsZero() {
		end = time.Now()
	}
	info := Info{
		RunID: r.ID, Kind: r.Kind, Status: r.outcome.Status, Background: r.background, Intent: r.Intent, Command: r.Command, Ports: r.Ports,
		StartedBy: r.Owner.Name, Seconds: int(r.elapsedLocked(end).Seconds()), Running: calls, ExitCode: r.outcome.Exit, Reason: r.outcome.Reason,
		StartedAt: r.Started.UTC().Format(time.RFC3339), TimeoutMins: int(r.Timeout.Minutes()),
		Awaiting: r.waits > 0 && r.ended.IsZero(),
	}
	return info
}

func (r *Run) visibleTo(agent filelocks.Agent) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(agent.Ancestors) == 0 || r.Owner.ID == agent.ID || slices.Contains(r.Owner.Ancestors, agent.ID)
}

func runAgent(id string, spec Spec) filelocks.Agent {
	name := strings.TrimSpace(spec.Intent)
	if name == "" {
		name = id
	}
	return filelocks.Agent{
		ID:        "run-" + id,
		Name:      spec.Owner.Name + ", " + string(spec.Kind) + " " + name,
		Ancestors: append(slices.Clone(spec.Owner.Ancestors), spec.Owner.ID),
	}
}
