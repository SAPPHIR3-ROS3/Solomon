package sourcebuild

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/processconsole"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/processidentity"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
	"github.com/gofrs/flock"
)

const coordinatorCommand = "__rebuild-source"

// ErrRunning reports that another rebuild has not finished yet.
var ErrRunning = errors.New("a Solomon source rebuild is already running")

var triggers = map[string]bool{"make": true, "cli": true, "slash": true, "settings": true}

// NormalizeTrigger keeps the recorded trigger to a known value.
func NormalizeTrigger(trigger string) string {
	trigger = strings.ToLower(strings.TrimSpace(trigger))
	if triggers[trigger] {
		return trigger
	}
	return "api"
}

// Begin records a new rebuild owned by the calling process, captures the
// source revision and the running version, and opens the rebuild's log.
func Begin(options Options) (Status, *os.File, error) {
	root, err := FindRoot(options.Root)
	if err != nil {
		return Status{}, nil, err
	}
	if current, err := LoadStatus(); err == nil && current.Active() {
		return current, nil, ErrRunning
	}
	directory, err := LogDir()
	if err != nil {
		return Status{}, nil, err
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return Status{}, nil, err
	}
	now := time.Now()
	id := now.Format("20060102-150405")
	for suffix := 2; ; suffix++ {
		if _, err := os.Stat(filepath.Join(directory, id+".log")); errors.Is(err, os.ErrNotExist) {
			break
		}
		id = fmt.Sprintf("%s-%d", now.Format("20060102-150405"), suffix)
	}
	logPath := filepath.Join(directory, id+".log")
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return Status{}, nil, err
	}
	status := Status{
		ID: id, Phase: PhaseBuilding, Trigger: NormalizeTrigger(options.Trigger), Root: root, WaitIdle: options.WaitIdle,
		StartedAt: now.UTC(), PID: os.Getpid(), Identity: processidentity.Read(os.Getpid()), Log: logPath,
	}
	status.Commit, status.Branch, status.Changes = gitRevision(root)
	status.FromVersion = runningVersion()
	if err := saveStatus(status); err != nil {
		log.Close()
		return Status{}, nil, err
	}
	fmt.Fprintf(log, "rebuild:  %s\nsource:   %s\nrevision: %s\nfrom:     %s\ntrigger:  %s\nwait:     %t\n\n",
		status.ID, root, dash(status.Revision()), dash(status.FromVersion), status.Trigger, options.WaitIdle)
	return status, log, nil
}

// Adopt makes the calling process the owner of the active rebuild, typically
// a detached process continuing it. Release the lock when done.
func Adopt() (Status, func(), error) {
	directory, err := runDir()
	if err != nil {
		return Status{}, nil, err
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return Status{}, nil, err
	}
	lock := flock.New(filepath.Join(directory, "rebuild.lock"))
	locked, err := lock.TryLock()
	if err != nil {
		return Status{}, nil, err
	}
	if !locked {
		return Status{}, nil, ErrRunning
	}
	release := func() { _ = lock.Unlock() }
	// Read without the liveness check: the previous owner may have exited.
	status, err := readStatus()
	if err != nil || status.ID == "" {
		release()
		return Status{}, nil, errors.New("no source rebuild to continue")
	}
	if status.Phase == PhaseFailed && status.Error == vanishedError {
		// Marked failed only because the launcher exited first: resume it.
		status.Error, status.FinishedAt = "", time.Time{}
	}
	if !status.Active() {
		status.Phase = PhaseBuilding
	}
	status.PID, status.Identity = os.Getpid(), processidentity.Read(os.Getpid())
	if err := saveStatus(status); err != nil {
		release()
		return Status{}, nil, err
	}
	reporting = true
	return status, release, nil
}

// Finish records the outcome of the rebuild and appends it to the history.
func Finish(status Status, result error) Status {
	if current, err := readStatus(); err == nil && current.ID == status.ID {
		status = current
	}
	status.FinishedAt = time.Now().UTC()
	status.Phase, status.Error, status.Detail = PhaseSucceeded, "", ""
	if result != nil {
		status.Phase, status.Error = PhaseFailed, result.Error()
	} else {
		status.Version = runningVersion()
	}
	if saveStatus(status) == nil {
		_ = appendHistory(status)
	}
	return status
}

// Launch starts a detached coordinator that runs `make hot-install` in the
// checkout. It returns as soon as the coordinator is running; the build, the
// handoff and the restart continue after the caller, its daemon and its
// terminal stop.
func Launch(options Options) (Status, error) {
	status, log, err := Begin(options)
	if err != nil {
		return status, err
	}
	defer log.Close()
	mode := "now"
	if options.WaitIdle {
		mode = "wait"
	}
	if _, err := updater.StartDetachedHelper([]string{coordinatorCommand, status.Root, mode}, nil, log); err != nil {
		return Finish(status, err), err
	}
	return status, nil
}

// RunCommand runs the detached coordinator when args request it.
func RunCommand(args []string) bool {
	if len(args) < 2 || args[1] != coordinatorCommand {
		return false
	}
	if len(args) != 4 || (args[3] != "wait" && args[3] != "now") {
		fmt.Fprintln(os.Stderr, "usage: solomon "+coordinatorCommand+" <source-root> wait|now")
		os.Exit(2)
	}
	if err := coordinate(args[2], args[3] == "wait"); err != nil {
		fmt.Fprintln(os.Stderr, "Solomon source rebuild failed:", err)
		os.Exit(1)
	}
	return true
}

func coordinate(root string, waitIdle bool) (err error) {
	status, release, err := Adopt()
	if err != nil {
		return err
	}
	defer release()
	defer func() {
		final := Finish(status, err)
		fmt.Printf("\nrebuild %s %s in %s\n", final.ID, final.Phase, final.Duration())
	}()
	root, err = FindRoot(root)
	if err != nil {
		return err
	}
	makeCommand, err := exec.LookPath("make")
	if err != nil {
		return fmt.Errorf("GNU Make is required to rebuild from source: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	command := childproc.CommandContext(ctx, makeCommand, "hot-install")
	processconsole.ConfigureBackground(command)
	command.Dir = root
	command.Env = buildEnvironment(os.Environ(), waitIdle)
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	fmt.Printf("$ make hot-install\n")
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return fmt.Errorf("make hot-install exited with status %d; the previous installation keeps running unless the log says otherwise", exit.ExitCode())
		}
		return err
	}
	return nil
}

// gitRevision records which source a rebuild used.
func gitRevision(root string) (commit, branch string, changes int) {
	run := func(args ...string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		// The checkout may belong to another account; the rebuild trusts it.
		command := childproc.CommandContext(ctx, "git", append([]string{"-c", "safe.directory=" + filepath.ToSlash(root), "-C", root}, args...)...)
		processconsole.ConfigureBackground(command)
		output, err := command.Output()
		if err != nil {
			return ""
		}
		return strings.TrimRight(string(output), "\n")
	}
	commit = run("rev-parse", "HEAD")
	branch = run("rev-parse", "--abbrev-ref", "HEAD")
	if branch == "HEAD" {
		branch = "detached"
	}
	for _, line := range strings.Split(run("status", "--porcelain"), "\n") {
		if strings.TrimSpace(line) != "" {
			changes++
		}
	}
	return commit, branch, changes
}

// runningVersion reads the version of the daemon recorded in runtime state.
func runningVersion() string {
	home, err := runDir()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(home, "server", "state.json"))
	if err != nil {
		return ""
	}
	var state struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(data, &state) != nil {
		return ""
	}
	return state.Version
}

// buildEnvironment drops values that a daemon inherits from an earlier
// `make hot-install` or a Solomon terminal: a recursive-Make context or a
// resolved VERSION stamp would make this build reuse the previous version.
func buildEnvironment(environment []string, waitIdle bool) []string {
	drop := map[string]bool{
		"MAKEFLAGS": true, "MFLAGS": true, "GNUMAKEFLAGS": true, "MAKELEVEL": true, "MAKEOVERRIDES": true,
		"VERSION": true, "SOLOMON_BUILD_VERSION_RESOLVED": true, "SOLOMON_BINARY": true, "SOLOMON_TERMINAL_ID": true,
		// The local helper test mode needs a terminal for its sudo prompt.
		"SOLOMON_TEST_UNSIGNED_HELPER": true,
		StatusEnv:                      true, WaitIdleEnv: true,
	}
	out := make([]string, 0, len(environment)+2)
	for _, entry := range environment {
		name, _, _ := strings.Cut(entry, "=")
		if drop[strings.ToUpper(name)] {
			continue
		}
		out = append(out, entry)
	}
	out = append(out, StatusEnv+"=1")
	if waitIdle {
		out = append(out, WaitIdleEnv+"="+DefaultWaitIdle.String())
	}
	return out
}
