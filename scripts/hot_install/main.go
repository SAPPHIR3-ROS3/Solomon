// hot_install coordinates Make's source installation with native client shutdown.
//
// The build runs in the caller's terminal. The handoff (stop, install, restart)
// runs in a detached process whose output is streamed back, because stopping
// Solomon kills its terminals and chat tools: `make hot-install` therefore also
// works from inside Solomon. Every run is recorded as a source rebuild.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	helperinstall "github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/lifecycle"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/processconsole"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sourcebuild"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/keeper"
)

const handoffCommand = "__handoff"

// plan is everything the detached handoff needs from the build.
type plan struct {
	Target            string        `json:"target"`
	Root              string        `json:"root"`
	Make              string        `json:"make"`
	BinDir            string        `json:"bin_dir"`
	Stage             string        `json:"stage"`
	CursorStage       string        `json:"cursor_stage"`
	WaitIdle          time.Duration `json:"wait_idle"`
	StopBeforePrepare bool          `json:"stop_before_prepare"`
	Prepared          bool          `json:"prepared"`
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == handoffCommand {
		os.Exit(runHandoff(os.Args[2]))
	}
	if len(os.Args) != 4 && !(len(os.Args) == 5 && os.Args[4] == "--now") {
		fmt.Fprintln(os.Stderr, "usage: hot_install <solomon-binary> <make> <bin-directory> [--now]")
		os.Exit(1)
	}
	target, err := filepath.Abs(os.Args[1])
	if err != nil {
		fail(err)
	}
	root, err := os.Getwd()
	if err != nil {
		fail(err)
	}
	inside, rawWait, waitSet := sourcebuild.ClaimCoordinatorEnvironment()
	waitIdle, err := waitIdleBudget(rawWait, waitSet, inside, len(os.Args) == 5)
	if err != nil {
		fail(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute+waitIdle)
	defer cancel()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		fail(err)
	}
	stage, err := os.MkdirTemp(filepath.Dir(target), ".solomon-install-*")
	if err != nil {
		fail(err)
	}
	cursorStage, err := newCursorStage()
	if err != nil {
		_ = os.RemoveAll(stage)
		fail(err)
	}
	p := plan{Target: target, Root: root, Make: os.Args[2], BinDir: os.Args[3], Stage: stage, CursorStage: cursorStage, WaitIdle: waitIdle}
	state, _ := serverruntime.LoadState()
	p.StopBeforePrepare = lifecycle.SourceInstallNeedsStoppedPreparation(runtime.GOOS, filepath.Join(root, "gui"), state, func() bool {
		command := exec.CommandContext(ctx, "npm", "ls", "--depth=0", "--silent")
		processconsole.ConfigureBackground(command)
		command.Dir = filepath.Join(root, "gui")
		command.Stdout, command.Stderr = io.Discard, io.Discard
		return command.Run() == nil
	})
	if inside {
		// Started by the rebuild coordinator, which is already detached.
		err := p.install(ctx, os.Stdout)
		p.cleanup()
		if err == nil {
			// No terminal here: sudo cannot ask for a password.
			err = installPermissionHelper(ctx, os.Stdout, false)
		}
		if err != nil {
			fail(err)
		}
		fmt.Println("Solomon daemon and previously open native clients restarted.")
		return
	}
	if err := runInForeground(ctx, p); err != nil {
		fail(err)
	}
}

// runInForeground builds in this terminal, then hands the installation to a
// detached process and streams its output until Solomon has restarted.
func runInForeground(ctx context.Context, p plan) (err error) {
	status, log, err := sourcebuild.Begin(sourcebuild.Options{Root: p.Root, WaitIdle: p.WaitIdle > 0, Trigger: "make"})
	if errors.Is(err, sourcebuild.ErrRunning) {
		p.cleanup()
		return fmt.Errorf("a Solomon rebuild (%s) is already running; see %s", status.ID, status.Log)
	}
	if err != nil {
		p.cleanup()
		return err
	}
	handedOff := false
	defer func() {
		if !handedOff {
			p.cleanup()
			sourcebuild.Finish(status, err)
		}
		log.Close()
	}()
	fmt.Printf("Rebuild %s · log: %s\n", status.ID, status.Log)
	out := io.MultiWriter(os.Stdout, log)
	if !p.StopBeforePrepare {
		if err := p.prepare(ctx, out); err != nil {
			return fmt.Errorf("%w (running service preserved)", err)
		}
		p.Prepared = true
	}
	// The helper comes from the signed release, not from this build. Install it
	// while this terminal can still answer a sudo prompt: a Solomon terminal
	// closes as soon as the handoff stops Solomon.
	if err := installPermissionHelper(ctx, out, true); err != nil {
		return err
	}
	planPath := filepath.Join(p.Stage, "handoff.json")
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err := os.WriteFile(planPath, data, 0o600); err != nil {
		return err
	}
	offset, _ := log.Seek(0, io.SeekCurrent)
	if _, err := updater.StartDetachedHelper([]string{handoffCommand, planPath}, nil, log); err != nil {
		return fmt.Errorf("start detached handoff: %w", err)
	}
	handedOff = true
	if os.Getenv("SOLOMON_TERMINAL_ID") != "" {
		fmt.Println("\nThis Solomon terminal closes when Solomon stops; the installation continues and is recorded in the log above.")
	}
	interrupt, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	final, err := sourcebuild.Follow(interrupt, os.Stdout, offset)
	if err != nil {
		return err
	}
	if final.Active() {
		fmt.Printf("\nStopped following; the installation continues in the background (%s).\n", final.Log)
		return nil
	}
	if final.Phase == sourcebuild.PhaseFailed {
		return errors.New(final.Error)
	}
	return nil
}

// runHandoff continues a rebuild in a detached process.
func runHandoff(planPath string) int {
	data, err := os.ReadFile(planPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "hot-install handoff:", err)
		return 1
	}
	var p plan
	if err := json.Unmarshal(data, &p); err != nil {
		fmt.Fprintln(os.Stderr, "hot-install handoff:", err)
		return 1
	}
	defer p.cleanup()
	status, release, err := sourcebuild.Adopt()
	if err != nil {
		fmt.Fprintln(os.Stderr, "hot-install handoff:", err)
		return 1
	}
	defer release()
	// The restarted daemon must not believe it runs in the closed terminal,
	// nor pass the local helper test mode on to later installations.
	_ = os.Unsetenv("SOLOMON_TERMINAL_ID")
	_ = os.Unsetenv("SOLOMON_TEST_UNSIGNED_HELPER")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute+p.WaitIdle)
	defer cancel()
	err = p.install(ctx, os.Stdout)
	final := sourcebuild.Finish(status, err)
	if err != nil {
		fmt.Fprintln(os.Stderr, "hot-install failed:", err)
		return 1
	}
	fmt.Printf("\nSolomon daemon and previously open native clients restarted (rebuild %s, %s).\n", final.ID, final.Duration())
	return 0
}

func newCursorStage() (string, error) {
	cursorRoot := strings.TrimSpace(os.Getenv("SOLOMON_CURSOR_API_ROOT"))
	if cursorRoot == "" {
		home, err := paths.SolomonHome()
		if err != nil {
			return "", err
		}
		cursorRoot = filepath.Join(home, "integrations", "cursor")
	}
	if err := os.MkdirAll(filepath.Dir(cursorRoot), 0755); err != nil {
		return "", err
	}
	return os.MkdirTemp(filepath.Dir(cursorRoot), ".cursor-install-*")
}

func (p plan) cleanup() {
	_ = os.RemoveAll(p.Stage)
	_ = os.RemoveAll(p.CursorStage)
}

func (p plan) runner(ctx context.Context, out io.Writer) func(string, ...string) error {
	return func(name string, args ...string) error {
		command := exec.CommandContext(ctx, name, args...)
		processconsole.ConfigureBackground(command)
		command.Dir = p.Root
		command.Stdin, command.Stdout, command.Stderr = os.Stdin, out, out
		if file, ok := out.(*os.File); ok {
			// Keep a terminal for tools that check for one.
			command.Stdout, command.Stderr = file, file
		}
		return command.Run()
	}
}

func (p plan) prepare(ctx context.Context, out io.Writer) error {
	run := p.runner(ctx, out)
	stagedCLI := filepath.Join(p.Stage, filepath.Base(p.Target))
	stagedStandalone := filepath.Join(p.Stage, standaloneBinary())
	if err := run(p.Make, "install-prepare", "OUT="+stagedCLI, "STANDALONE_OUT="+stagedStandalone); err != nil {
		return fmt.Errorf("prepare installation: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	fmt.Fprintln(out, "\nPreparing Cursor integration dependencies...")
	if err := run("go", "run", "scripts/cursor_bundler.go", "prepare-install", p.CursorStage); err != nil {
		return fmt.Errorf("prepare Cursor dependencies: %w", err)
	}
	fmt.Fprintln(out, "\nPreparing the signed release that opens the vault for this build...")
	home, err := paths.SolomonHome()
	if err == nil {
		err = keeper.Prepare(ctx, home, out)
	}
	if err != nil {
		fmt.Fprintf(out, "Vault not prepared: %v\n", err)
	}
	return nil
}

// install runs the handoff, preparing first when the build has not run yet.
func (p plan) install(ctx context.Context, out io.Writer) error {
	run := p.runner(ctx, out)
	gui := filepath.Join(p.Root, "gui")
	stagedCLI := filepath.Join(p.Stage, filepath.Base(p.Target))
	desktop := filepath.Join(p.Root, "gui", "desktop", "build", "bin", "solomon-desktop")
	if runtime.GOOS == "windows" {
		desktop += ".exe"
	} else if runtime.GOOS == "darwin" {
		desktop = filepath.Join(filepath.Dir(desktop), "Solomon.app")
	}
	standaloneName := standaloneBinary()
	version := os.Getenv("VERSION")
	if version == "" {
		version = "dev"
	}
	prepare := func() error {
		if p.Prepared {
			return nil
		}
		return p.prepare(ctx, out)
	}
	deploy := func() error {
		step(out, 7, "Install Solomon CLI, desktop and standalone")
		if err := updater.CommitInstall(stagedCLI, p.Target); err != nil {
			return err
		}
		if err := updater.InstallBuiltDesktop(ctx, version, p.Target, desktop, out); err != nil {
			return err
		}
		stagedStandalone := filepath.Join(p.Stage, standaloneName)
		if err := updater.CommitInstall(stagedStandalone, filepath.Join(filepath.Dir(p.Target), standaloneName)); err != nil {
			return err
		}
		return run(p.Make, "install-deploy", "BIN_DIR="+p.BinDir, "CURSOR_STAGE="+p.CursorStage)
	}
	handoff := func(install func() error) error {
		if p.WaitIdle > 0 {
			err := lifecycle.WaitForIdleDaemon(ctx, p.WaitIdle, func(active int) {
				fmt.Fprintf(out, "\nWaiting for %d running chat(s) to finish before restarting Solomon (make hot-install NOW=1 skips this)...\n", active)
				sourcebuild.ReportPhase(sourcebuild.PhaseWaiting, fmt.Sprintf("Waiting for %d running chat(s) to finish", active))
			})
			if err != nil {
				return err
			}
		}
		return lifecycle.HotInstallWithProgress(ctx, p.Target, gui, install, func(phase string) {
			switch phase {
			case "stop":
				step(out, 6, "Stop Solomon server and native clients")
				sourcebuild.ReportPhase(sourcebuild.PhaseInstalling, "Stopping Solomon and installing the new build")
			case "start":
				fmt.Fprintln(out, "\nRestarting and verifying Solomon server and native clients...")
				sourcebuild.ReportPhase(sourcebuild.PhaseInstalling, "Restarting Solomon")
			}
		})
	}
	if p.StopBeforePrepare {
		fmt.Fprintln(out, "\nGUI dependencies need repair; stopping the development runtime before npm ci to release Windows file locks.")
	}
	return lifecycle.PrepareAndInstallSource(p.StopBeforePrepare, prepare, deploy, handoff)
}

// installPermissionHelper installs or updates the Agent Permissions helper
// (solomonh). Only a changed helper needs administrator authorization.
func installPermissionHelper(ctx context.Context, out io.Writer, interactive bool) error {
	step(out, 5, "Install Agent Permissions helper")
	if os.Getenv("SOLOMON_TEST_UNSIGNED_HELPER") == "1" {
		return helperinstall.LocalTestHelper(ctx, out)
	}
	if err := helperinstall.PermissionHelper(ctx, out); err != nil {
		fmt.Fprintf(out, "Agent Permissions unchanged: %v\n", err)
		if !interactive {
			fmt.Fprintln(out, "Updating the Agent Permissions helper needs your administrator password: run make hot-install in a terminal.")
		}
	}
	return nil
}

// waitIdleBudget decides how long the handoff waits for running chats.
// `make hot-install` waits by default; NOW=1 (--now) or an explicit
// SOLOMON_HOT_INSTALL_WAIT_IDLE overrides it.
func waitIdleBudget(raw string, set, inside, now bool) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	switch {
	case now:
		return 0, nil
	case !set || raw == "":
		if inside {
			return 0, nil
		}
		return sourcebuild.DefaultWaitIdle, nil
	}
	if raw == "0" {
		return 0, nil
	}
	budget, err := time.ParseDuration(raw)
	if err != nil || budget < 0 {
		return 0, fmt.Errorf("%s must be a duration such as 30m", sourcebuild.WaitIdleEnv)
	}
	return budget, nil
}

func step(out io.Writer, number int, label string) {
	fmt.Fprintf(out, "\n── %d/10 %s ──\n", number, label)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "hot-install failed:", err)
	os.Exit(1)
}

// standaloneBinary is the standalone executable's file name on this platform.
func standaloneBinary() string {
	if runtime.GOOS == "windows" {
		return "solomon-standalone.exe"
	}
	return "solomon-standalone"
}
