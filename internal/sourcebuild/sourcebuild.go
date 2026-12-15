// Package sourcebuild rebuilds and reinstalls Solomon from a local checkout
// while Solomon itself is running. A detached coordinator runs
// `make hot-install`, so the build survives the daemon, PTY and agent shutdown
// that the installation handoff performs. Every rebuild keeps its own log and
// a history entry recording the source revision and the outcome.
package sourcebuild

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/processidentity"
)

// ModulePath identifies a Solomon source checkout by its go.mod module.
const ModulePath = "github.com/SAPPHIR3-ROS3/Solomon/v2026"

// Phases reported in Status.Phase.
const (
	PhaseIdle       = "idle"
	PhaseBuilding   = "building"
	PhaseWaiting    = "waiting"
	PhaseInstalling = "installing"
	PhaseSucceeded  = "succeeded"
	PhaseFailed     = "failed"
)

// StatusEnv is set for the coordinator's `make hot-install` so the install
// script can report its handoff phases back to the status file.
const StatusEnv = "SOLOMON_REBUILD_STATUS"

// WaitIdleEnv makes `make hot-install` wait, after building and before
// stopping the daemon, until no chat run is active. The value is a duration.
const WaitIdleEnv = "SOLOMON_HOT_INSTALL_WAIT_IDLE"

const vanishedError = "the rebuild coordinator stopped before reporting a result; see the rebuild log"

// DefaultWaitIdle bounds how long a rebuild waits for running chats to finish.
const DefaultWaitIdle = 30 * time.Minute

// Options describe a rebuild request.
type Options struct {
	Root     string
	WaitIdle bool
	// Trigger names where the rebuild was requested: make, cli, slash or settings.
	Trigger string
}

// Status describes a source rebuild. The latest one persists across the
// restart it performs, so the new daemon can report how it ended; finished
// rebuilds are appended to the history.
type Status struct {
	ID          string    `json:"id,omitempty"`
	Phase       string    `json:"phase"`
	Trigger     string    `json:"trigger,omitempty"`
	Root        string    `json:"root,omitempty"`
	Commit      string    `json:"commit,omitempty"`
	Branch      string    `json:"branch,omitempty"`
	Changes     int       `json:"uncommitted_changes,omitempty"`
	FromVersion string    `json:"from_version,omitempty"`
	Version     string    `json:"version,omitempty"`
	WaitIdle    bool      `json:"wait_idle"`
	StartedAt   time.Time `json:"started_at,omitzero"`
	FinishedAt  time.Time `json:"finished_at,omitzero"`
	PID         int       `json:"pid,omitempty"`
	Identity    string    `json:"identity,omitempty"`
	Error       string    `json:"error,omitempty"`
	Detail      string    `json:"detail,omitempty"`
	Log         string    `json:"log,omitempty"`
	// LogTail and History are filled only in status responses.
	LogTail []string `json:"log_tail,omitempty"`
	History []Status `json:"history,omitempty"`
}

// Active reports whether the rebuild is still in progress.
func (s Status) Active() bool {
	switch s.Phase {
	case PhaseBuilding, PhaseWaiting, PhaseInstalling:
		return true
	}
	return false
}

// Duration is the elapsed time of a finished rebuild.
func (s Status) Duration() time.Duration {
	if s.StartedAt.IsZero() || s.FinishedAt.IsZero() {
		return 0
	}
	return s.FinishedAt.Sub(s.StartedAt).Round(time.Second)
}

// FindRoot returns the Solomon checkout containing start.
func FindRoot(start string) (string, error) {
	start = strings.TrimSpace(start)
	if start == "" {
		return "", errors.New("no source directory given")
	}
	if strings.HasPrefix(start, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			start = filepath.Join(home, strings.TrimPrefix(start, "~"))
		}
	}
	directory, err := filepath.Abs(filepath.Clean(start))
	if err != nil {
		return "", err
	}
	for {
		if isRoot(directory) {
			return directory, nil
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return "", fmt.Errorf("%s is not inside a Solomon source checkout (go.mod module %s with a Makefile)", start, ModulePath)
		}
		directory = parent
	}
}

func isRoot(directory string) bool {
	if info, err := os.Stat(filepath.Join(directory, "scripts", "hot_install")); err != nil || !info.IsDir() {
		return false
	}
	if _, err := os.Stat(filepath.Join(directory, "Makefile")); err != nil {
		return false
	}
	file, err := os.Open(filepath.Join(directory, "go.mod"))
	if err != nil {
		return false
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && fields[0] == "module" {
			return strings.Trim(fields[1], `"`) == ModulePath
		}
	}
	return false
}

func runDir() (string, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "run"), nil
}

// StatusPath is the persisted status of the latest rebuild.
func StatusPath() (string, error) {
	directory, err := runDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(directory, "rebuild.json"), nil
}

// LogDir holds one log per rebuild, named after the rebuild ID, and the
// history of finished rebuilds.
func LogDir() (string, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "logs", "update", "rebuild"), nil
}

// LoadStatus reads the latest rebuild, marking one whose coordinator vanished
// (crash, reboot or kill) as failed so it never appears stuck.
func LoadStatus() (Status, error) {
	status, err := readStatus()
	if err != nil {
		return status, err
	}
	if status.Active() && !coordinatorAlive(status) {
		status.Phase = PhaseFailed
		status.Error = vanishedError
		if status.FinishedAt.IsZero() {
			status.FinishedAt = time.Now().UTC()
		}
		if saveStatus(status) == nil {
			_ = appendHistory(status)
		}
	}
	return status, nil
}

func readStatus() (Status, error) {
	path, err := StatusPath()
	if err != nil {
		return Status{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Status{Phase: PhaseIdle}, nil
	}
	if err != nil {
		return Status{}, err
	}
	var status Status
	if err := json.Unmarshal(data, &status); err != nil {
		return Status{Phase: PhaseIdle}, nil
	}
	return status, nil
}

// StatusWithLog adds the last lines of the rebuild log and recent history.
func StatusWithLog(lines, history int) (Status, error) {
	status, err := LoadStatus()
	if err != nil {
		return status, err
	}
	if status.Log != "" && lines > 0 {
		status.LogTail = tail(status.Log, lines)
	}
	if history > 0 {
		status.History, _ = LoadHistory(history)
	}
	return status, nil
}

func coordinatorAlive(status Status) bool {
	if status.PID <= 0 {
		return false
	}
	identity := processidentity.Read(status.PID)
	return identity != "" && (status.Identity == "" || identity == status.Identity)
}

func saveStatus(status Status) error {
	path, err := StatusPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	status.LogTail, status.History = nil, nil
	data, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".rebuild-*.json")
	if err != nil {
		return err
	}
	_, err = temporary.Write(data)
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temporary.Name(), path)
	}
	if err != nil {
		_ = os.Remove(temporary.Name())
	}
	return err
}

var reporting bool

// ClaimCoordinatorEnvironment reads the variables the coordinator passes to
// `make hot-install` and removes them, so the daemon and clients that the
// installation restarts do not inherit them. It reports whether the coordinator
// started this installation and returns the wait budget, if set.
func ClaimCoordinatorEnvironment() (inside bool, wait string, set bool) {
	reporting = reporting || os.Getenv(StatusEnv) == "1"
	wait, set = os.LookupEnv(WaitIdleEnv)
	_ = os.Unsetenv(StatusEnv)
	_ = os.Unsetenv(WaitIdleEnv)
	return reporting, wait, set
}

// ReportPhase records a handoff phase from inside `make hot-install`. It does
// nothing unless this process belongs to a rebuild: started by the
// coordinator, or one that adopted the rebuild.
func ReportPhase(phase, detail string) {
	if !reporting && os.Getenv(StatusEnv) != "1" {
		return
	}
	status, err := LoadStatus()
	if err != nil || !status.Active() {
		return
	}
	status.Phase, status.Detail = phase, detail
	_ = saveStatus(status)
}

func tail(path string, lines int) []string {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	const window = 64 << 10
	if info, err := file.Stat(); err == nil && info.Size() > window {
		_, _ = file.Seek(info.Size()-window, 0)
	}
	var out []string
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		// Progress bars redraw with carriage returns; keep the final frame.
		line := scanner.Text()
		if index := strings.LastIndex(line, "\r"); index >= 0 {
			line = line[index+1:]
		}
		line = strings.TrimRight(stripANSI(line), " \t")
		if line == "" {
			continue
		}
		out = append(out, line)
		if len(out) > lines {
			out = out[1:]
		}
	}
	return out
}

func stripANSI(value string) string {
	if !strings.Contains(value, "\x1b") {
		return value
	}
	var builder strings.Builder
	for index := 0; index < len(value); index++ {
		if value[index] != 0x1b {
			builder.WriteByte(value[index])
			continue
		}
		if index+1 < len(value) && value[index+1] == '[' {
			index += 2
			for index < len(value) && (value[index] < '@' || value[index] > '~') {
				index++
			}
		}
	}
	return builder.String()
}
