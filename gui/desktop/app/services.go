package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support/delivery"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support/launcher"
)

var servicesRestart sync.Mutex

func (b *ServerBridge) SendReport(note string, clientErrors []string) (saved bool, err error) {
	started := time.Now()
	params := map[string]any{"surface": "desktop", "client_errors": len(clientErrors)}
	cli, err := desktopCLI()
	if err == nil {
		saved, err = launcher.Run(context.Background(), cli, launcher.Request{Note: note, ClientErrors: clientErrors})
	}
	if err != nil {
		params["process_error"] = err.Error()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var outcome delivery.Outcome
		outcome, err = support.Submit(ctx, note, clientErrors)
		saved = outcome.Saved
	}
	params["duration_ms"] = time.Since(started).Milliseconds()
	if err != nil {
		params["error"] = err.Error()
		logging.Diagnostic("support report failed", params)
		return false, err
	}
	params["saved"] = saved
	logging.Diagnostic("support report accepted", params)
	return saved, nil
}

func (b *ServerBridge) RestartServices() error {
	if b.ctx == nil {
		return fmt.Errorf("Desktop is not initialized")
	}
	if agentpermissions.IsAdministrator() {
		return fmt.Errorf("open a non-elevated Solomon desktop to restart services")
	}
	if !servicesRestart.TryLock() {
		return fmt.Errorf("a service restart is already running")
	}
	defer servicesRestart.Unlock()
	started := time.Now()
	fail := func(stage string, err error) error {
		logging.Diagnostic("desktop services restart failed", map[string]any{"stage": stage, "error": err.Error(), "duration_ms": time.Since(started).Milliseconds()})
		return fmt.Errorf("%s: %w", stage, err)
	}
	logging.Diagnostic("desktop services restart requested", nil)
	if err := authorizeServicesRestart(b.ctx); err != nil {
		return fail("system authorization or helper restart", err)
	}
	logging.Diagnostic("desktop services restart authorized", map[string]any{"duration_ms": time.Since(started).Milliseconds()})
	daemonControlMu.Lock()
	defer daemonControlMu.Unlock()
	daemonDisabled.Store(true)
	defer func() {
		daemonDisabled.Store(false)
		serverruntime.SetDesktopRecovery(recoverDesktopServer)
	}()
	if err := forceStopDaemon(); err != nil {
		return fail("stop daemon", err)
	}
	daemonDisabled.Store(false)
	if err := ensureDesktopServer(); err != nil {
		return fail("start daemon", err)
	}
	logging.Diagnostic("desktop services restarted", map[string]any{"duration_ms": time.Since(started).Milliseconds()})
	return nil
}

func authorizeServicesRestart(ctx context.Context) error {
	if runtime.GOOS == "windows" {
		if helper, err := agentpermissions.InstalledHelper(); err == nil {
			return launchPermissionHelper(ctx, helper, []string{"services", "restart"})
		}
		return agentpermissions.Elevate(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), []string{"/d", "/c", "exit", "0"})
	}
	for _, candidate := range []string{"/usr/bin/true", "/bin/true"} {
		if _, err := os.Stat(candidate); err == nil {
			return agentpermissions.Elevate(ctx, candidate, nil)
		}
	}
	return fmt.Errorf("system authorization is unavailable: true is missing")
}

func forceStopDaemon() error {
	cli, err := desktopCLI()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	output, stopErr := exec.CommandContext(ctx, cli, "server", "stop").CombinedOutput()
	cancel()
	stopDetail := strings.TrimSpace(string(output))
	if stopErr != nil {
		stopDetail = fmt.Sprintf("%v: %s", stopErr, stopDetail)
	}
	if waitDaemonLock(3*time.Second) == nil {
		return nil
	}
	state, err := serverruntime.LoadState()
	if err != nil {
		return fmt.Errorf("the daemon still holds its lock after \"server stop\" (%s) and its state is unreadable: %w", stopDetail, err)
	}
	logging.Diagnostic("desktop forcing daemon stop", map[string]any{"pid": state.PID, "stop_result": stopDetail})
	serverruntime.ForceStop(state)
	if err := waitDaemonLock(15 * time.Second); err != nil {
		return fmt.Errorf("daemon %d still holds its lock after a forced stop (\"server stop\": %s): %w", state.PID, stopDetail, err)
	}
	return nil
}

func waitDaemonLock(timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return serverruntime.WaitForShutdown(ctx)
}
