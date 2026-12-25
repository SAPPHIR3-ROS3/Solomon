package server

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon/server/detach"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/gofrs/flock"
)

// ensureDaemon starts the daemon with starter unless one runs. Commands started
// together start one daemon. It prints nothing: programs read their output.
func ensureDaemon(ctx context.Context, starter daemonStarter) error {
	// What was read while the daemon was off must not outlive its start.
	defer serverruntime.ForgetDaemonState()
	if _, err := serverruntime.LoadRunningState(ctx); err == nil {
		return nil
	}
	home, err := paths.SolomonHome()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	waiting, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	lock := flock.New(filepath.Join(home, "daemon-start.lock"))
	if _, err := lock.TryLockContext(waiting, 50*time.Millisecond); err != nil {
		return err
	}
	defer lock.Unlock()
	if _, err := serverruntime.LoadRunningState(ctx); err == nil {
		return nil
	}
	// In its home the daemon does not keep the directory of the command in use
	// and does not read the .env file of a project.
	_, err = launchDaemon(configuredRun(), home, starter)
	if err != nil {
		// solomon server start or the terminal may have been faster.
		if _, running := serverruntime.LoadRunningState(ctx); running == nil {
			return nil
		}
	}
	return err
}

func EnsureDaemon(ctx context.Context) error {
	return ensureDaemon(ctx, startDaemon)
}

type startedDaemon struct {
	pid    int
	exited <-chan error
	kill   func()
}

// configuredRun returns the arguments that start the daemon in the mode the user
// chose. A command does not install the development dependencies: without them,
// or with a wrong directory, the daemon starts with the built-in interface.
func configuredRun() []string {
	mode, directory, err := config.ResolveServerDevelopment("normal", "")
	if err == nil && mode == "dev" {
		if _, err := os.Stat(filepath.Join(directory, "node_modules", "vite", "bin", "vite.js")); err == nil {
			return []string{"server", "run", "dev", directory}
		}
	}
	return []string{"server", "run", "normal"}
}

// startDirect starts the daemon as a detached child of this command.
func startDirect(executable string, args []string, directory string, logFile *os.File) (startedDaemon, error) {
	cmd := childproc.Command(executable, args...)
	cmd.Dir = directory
	cmd.Stdin = nil
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	detach.Configure(cmd)
	if err := cmd.Start(); err != nil {
		return startedDaemon{}, err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	return startedDaemon{pid: cmd.Process.Pid, exited: exited, kill: func() { _ = cmd.Process.Kill() }}, nil
}
