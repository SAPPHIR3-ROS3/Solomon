package app

import (
	"context"
	"fmt"
	"os/exec"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

var daemonControlMu sync.Mutex

func (b ServerBridge) DaemonRunning() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := serverruntime.LoadRunningState(ctx)
	return err == nil
}

// This binding stays available when the HTTP daemon is down.
func (b ServerBridge) SetDaemonEnabled(enabled bool) (bool, error) {
	daemonControlMu.Lock()
	defer daemonControlMu.Unlock()
	daemonDisabled.Store(!enabled)
	if enabled {
		if err := ensureDesktopServer(); err != nil {
			logging.Diagnostic("desktop daemon start failed", map[string]any{"error": err.Error()})
			return b.DaemonRunning(), err
		}
	} else if b.DaemonRunning() {
		cli, err := desktopCLI()
		if err != nil {
			return true, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		output, err := exec.CommandContext(ctx, cli, "server", "stop").CombinedOutput()
		if err != nil {
			logging.Diagnostic("desktop daemon stop failed", map[string]any{"error": err.Error(), "output": string(output)})
			return b.DaemonRunning(), fmt.Errorf("stop daemon: %w: %s", err, output)
		}
	}
	running := b.DaemonRunning()
	logging.Diagnostic("desktop daemon toggled", map[string]any{"enabled": enabled, "running": running})
	if running != enabled {
		return running, fmt.Errorf("daemon did not reach the requested state: requested running=%t, observed running=%t", enabled, running)
	}
	return running, nil
}
