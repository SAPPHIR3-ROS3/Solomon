package test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
)

// A command that starts a background process (a server) which inherits the
// output pipes must not keep the shell tool, and the file change lock it
// holds, open until that process exits.
func TestShellCommandReturnsWhenBackgroundProcessHoldsOutput(t *testing.T) {
	script := "sleep 30 &"
	if runtime.GOOS == "windows" {
		script = `cmd /c "start /b ping -n 30 127.0.0.1"`
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	// Not t.TempDir: the background process keeps its working directory busy.
	cmd := tools.NewShellCommand(ctx, os.TempDir(), script)
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	started := time.Now()
	err := cmd.Run()
	if elapsed := time.Since(started); elapsed > 20*time.Second {
		t.Fatalf("shell waited %s for its background process", elapsed)
	}
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		t.Fatalf("err=%v output=%s", err, output.String())
	}
}
