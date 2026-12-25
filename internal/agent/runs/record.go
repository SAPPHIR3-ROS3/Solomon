package runs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/processidentity"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooloutput"
)

var processStart = sync.OnceValue(func() string { return processidentity.Read(os.Getpid()) })

type savedRun struct {
	ID      string    `json:"id"`
	Kind    Kind      `json:"kind"`
	Intent  string    `json:"intent,omitempty"`
	Command string    `json:"command,omitempty"`
	Ports   []int     `json:"ports,omitempty"`
	Status  string    `json:"status"`
	Reason  string    `json:"reason,omitempty"`
	Exit    *int      `json:"exit,omitempty"`
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended"`
	PID     int       `json:"pid"`
	Process string    `json:"process"`
	Told    bool      `json:"told"`

	Child childProcess `json:"child"`
}

type childProcess struct {
	PID     int    `json:"pid,omitempty"`
	Process string `json:"process,omitempty"`
}

func (r *Run) SetProcess(pid int) {
	child := childProcess{PID: pid, Process: processidentity.Read(pid)}
	r.mu.Lock()
	r.child = child
	r.mu.Unlock()
	r.save()
}

func (c childProcess) kill() {
	if c.PID > 1 && c.Process != "" && processidentity.Read(c.PID) == c.Process {
		killTree(c.PID)
	}
}

func (r *Run) save() {
	r.mu.Lock()
	saved := savedRun{
		ID: r.ID, Kind: r.Kind, Intent: r.Intent, Command: r.Command, Ports: r.Ports, Status: r.outcome.Status, Reason: r.outcome.Reason,
		Exit: r.outcome.Exit, Started: r.Started, Ended: r.ended, PID: os.Getpid(), Process: processStart(), Told: r.told, Child: r.child,
	}
	r.mu.Unlock()
	saved.write(r.record)
}

func (s savedRun) write(path string) {
	data, err := json.Marshal(s)
	if err == nil {
		err = os.WriteFile(path+".tmp", data, 0o600)
	}
	if err == nil {
		err = os.Rename(path+".tmp", path)
	}
	if err != nil {
		logging.Diagnostic("run record not saved", map[string]any{"error": err.Error()})
	}
}

func (r *Run) forget() {
	_ = os.Remove(r.record)
	_ = os.Remove(r.Log.path)
}

func (r *Run) wasTold() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.told
}

func (r *Run) MarkTold() {
	r.mu.Lock()
	told := r.told
	r.told = true
	r.mu.Unlock()
	if !told {
		r.save()
	}
}

func (reg *Registry) TakeEndedShells(project, chat string, agent filelocks.Agent) []Info {
	var ended []Info
	for _, run := range reg.List(project, chat, agent) {
		if run.Kind == Shell && run.Outcome().Status != StatusRunning && !run.wasTold() {
			run.MarkTold()
			ended = append(ended, run.Info())
		}
	}
	return ended
}

func TakeLostShells(project, chat string) []Info {
	var ended []Info
	for path, saved := range savedRuns(project, chat) {
		if saved.Kind != Shell || saved.Told || saved.PID == os.Getpid() && saved.Process == processStart() || saved.alive() {
			continue
		}
		saved.Told = true
		if saved.Status == StatusRunning {
			saved.Child.kill()
			saved.Status, saved.Reason = StatusStopped, ErrShutdown.Error()
		}
		saved.write(path)
		ended = append(ended, saved.info())
	}
	return ended
}

func savedRuns(project, chat string) map[string]savedRun {
	ids := []string{chat}
	if aliases, err := chatstore.ChatAliases(project, chat); err == nil {
		ids = append(ids, aliases...)
	}
	found := map[string]savedRun{}
	for _, id := range ids {
		prefix, err := tooloutput.ChatFilePath(project, id, "run-")
		if err != nil {
			continue
		}
		paths, _ := filepath.Glob(prefix + "*.json")
		for _, path := range paths {
			data, err := os.ReadFile(path)
			var saved savedRun
			if err == nil && json.Unmarshal(data, &saved) == nil && saved.ID != "" {
				found[path] = saved
			}
		}
	}
	return found
}

func (s savedRun) alive() bool {
	return s.Status == StatusRunning && s.Process != "" && processidentity.Read(s.PID) == s.Process
}

func (s savedRun) info() Info {
	end := s.Ended
	if end.IsZero() {
		end = s.Started
	}
	return Info{
		RunID: s.ID, Kind: s.Kind, Status: s.Status, Background: true, Intent: s.Intent, Command: s.Command, Ports: s.Ports,
		Seconds: int(end.Sub(s.Started).Seconds()), ExitCode: s.Exit, Reason: s.Reason, StartedAt: s.Started.UTC().Format(time.RFC3339),
	}
}

func SavedLog(project, chat, id string) (*Log, Info, bool) {
	for path, saved := range savedRuns(project, chat) {
		if saved.ID == id {
			if saved.Status == StatusRunning && !saved.alive() {
				saved.Status, saved.Reason = StatusStopped, ErrShutdown.Error()
			}
			return &Log{path: strings.TrimSuffix(path, ".json") + ".log", read: map[string]int64{}}, saved.info(), true
		}
	}
	return nil, Info{}, false
}
