package gitrun

import (
	"context"
	"os"
	"os/exec"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

func Read(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := host(ctx, dir, nil, args...)
	cmd.Env = append(cmd.Environ(), "GIT_ALLOW_PROTOCOL=none", "GIT_TERMINAL_PROMPT=0")
	return cmd
}

func host(ctx context.Context, dir string, overrides []string, args ...string) *exec.Cmd {
	return hostWithHooks(ctx, dir, append([]string{"core.hooksPath=" + os.DevNull}, overrides...), args...)
}

func hostWithHooks(ctx context.Context, dir string, overrides []string, args ...string) *exec.Cmd {
	settings := []string{"core.fsmonitor=", "log.showSignature=false", "gc.auto=0", "maintenance.auto=false"}
	var full []string
	for _, setting := range append(settings, overrides...) {
		full = append(full, "-c", setting)
	}
	return plain(ctx, dir, append(full, args...)...)
}

func plain(ctx context.Context, dir string, args ...string) *exec.Cmd {
	return childproc.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
}
