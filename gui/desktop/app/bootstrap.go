package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"

	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func desktopCLI() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	base := strings.ToLower(filepath.Base(executable))
	if base == "solomon" || base == "solomon.exe" {
		if configured := os.Getenv("SOLOMON_BINARY"); configured != "" {
			return configured, nil
		}
		return executable, nil
	}
	name := "solomon"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	cli := filepath.Join(filepath.Dir(executable), name)
	if configured := os.Getenv("SOLOMON_BINARY"); configured != "" {
		cli = configured
	} else if _, err := os.Stat(cli); err != nil {
		if recorded := updater.DesktopCLI(executable); recorded != "" {
			if _, err := os.Stat(recorded); err == nil {
				return recorded, nil
			}
		}
		cli, err = exec.LookPath(name)
		if err != nil {
			return "", fmt.Errorf("Solomon CLI is missing: install %s next to solomon-desktop or set SOLOMON_BINARY", name)
		}
	}
	return cli, nil
}

const desktopStartTimeout = 45 * time.Second

var daemonDisabled atomic.Bool

func ensureDesktopServer() error {
	ctx, cancel := context.WithTimeout(context.Background(), desktopStartTimeout)
	defer cancel()
	return ensureDesktopServerContext(ctx)
}

func ensureDesktopServerContext(ctx context.Context) error {
	cli, err := desktopCLI()
	if err != nil {
		return err
	}
	_, err = serverruntime.EnsureRunning(ctx, cli)
	return err
}

func recoverDesktopServer(ctx context.Context) error {
	if daemonDisabled.Load() {
		return fmt.Errorf("the daemon was stopped from Settings")
	}
	started := time.Now()
	err := ensureDesktopServerContext(ctx)
	params := map[string]any{"duration_ms": time.Since(started).Milliseconds()}
	if err != nil {
		params["error"] = err.Error()
		params["timed_out"] = ctx.Err() != nil
		logging.Diagnostic("desktop daemon recovery failed", params)
	} else {
		logging.Diagnostic("desktop daemon available", params)
	}
	return err
}
