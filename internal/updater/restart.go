package updater

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
)

var ErrRestartScheduled = errors.New("restart scheduled after update")

var execInstallRestart = defaultExecInstallRestart

func SetExecInstallRestartHook(fn func(context.Context, string) error) func() {
	prev := execInstallRestart
	if fn == nil {
		execInstallRestart = defaultExecInstallRestart
	} else {
		execInstallRestart = fn
	}
	return func() { execInstallRestart = prev }
}

func ExecInstallRestart(ctx context.Context, tag string) error {
	return execInstallRestart(ctx, tag)
}

func defaultExecInstallRestart(ctx context.Context, tag string) error {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return fmt.Errorf("empty release tag")
	}
	switch runtime.GOOS {
	case "linux", "darwin", "windows":
		return launchCoordinatedUpdate(tag)
	default:
		return fmt.Errorf("unsupported OS: %s", runtime.GOOS)
	}
}
