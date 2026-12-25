package agentruntime

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/filechanges"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

type processWatch struct {
	mu      sync.Mutex
	before  *filechanges.Snapshot
	started time.Time
	byTools map[string]bool
}

func (r *Runtime) shellsSince(started time.Time) []string {
	var commands []string
	for _, run := range runs.Default.List(r.ProjHex, r.runsChat(), filelocks.Agent{}) {
		if run.Kind == runs.Shell && run.RunningSince(started) && !slices.Contains(commands, run.Command) {
			commands = append(commands, run.Command)
		}
	}
	return commands
}

func (r *Runtime) resumeProcessWatch() {
	if len(r.shellsSince(time.Now())) > 0 {
		r.watchProcessChanges()
	}
}

func (r *Runtime) watchProcessChanges() {
	if r.ProjRoot == "" || r.Cfg == nil || !r.Cfg.FileChangesEnabled() {
		return
	}
	w := &r.processWatch
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.before != nil {
		return
	}
	before, err := filechanges.Capture(r.ProjRoot)
	if err != nil {
		logging.Diagnostic("process file changes unavailable", map[string]any{"error": err.Error()})
		return
	}
	w.before, w.started, w.byTools = before, time.Now(), map[string]bool{}
}

func (w *processWatch) toolChanged(changes []filechanges.Change, committed []filechanges.Commit) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.before == nil {
		return
	}
	for _, change := range changes {
		w.byTools[change.Name] = true
	}
	for _, commit := range committed {
		w.byTools[commit.Name] = true
	}
}

func (w *processWatch) take() (*filechanges.Snapshot, time.Time, map[string]bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	before, started, byTools := w.before, w.started, w.byTools
	w.before, w.byTools = nil, nil
	return before, started, byTools
}

func (r *Runtime) dropProcessWatch() {
	if before, _, _ := r.processWatch.take(); before != nil {
		before.Close()
	}
}

func (r *Runtime) recordProcessChanges(seq int) {
	before, started, byTools := r.processWatch.take()
	if before == nil {
		return
	}
	defer before.Close()
	commands := r.shellsSince(started)
	if len(commands) == 0 {
		return
	}
	after, err := before.CaptureAfter(nil)
	if err != nil {
		logging.Diagnostic("process file changes unavailable", map[string]any{"error": err.Error()})
		return
	}
	defer after.Close()
	changes, err := filechanges.Compare(before, after)
	if err != nil {
		logging.Diagnostic("process file changes unavailable", map[string]any{"error": err.Error()})
		return
	}
	changes = slices.DeleteFunc(changes, func(change filechanges.Change) bool { return byTools[change.Name] })
	if len(changes) > 0 {
		r.recordChatFileChanges(seq, changes, nil, strings.Join(commands, " | "))
		r.checkpointRecordEditAt(currentCheckpoint, "shell", r.ProjRoot, "", nil)
	}
}
