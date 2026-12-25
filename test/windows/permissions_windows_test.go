package windows_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

const sharedPathEnv = "SOLOMON_TEST_SHARED_PATH"

// Each sandbox adds and removes its own entry on the paths it shares with the
// others, such as an attachment or the null device.
func TestSandboxesOfSeveralProcessesShareAPath(t *testing.T) {
	shared := os.Getenv(sharedPathEnv)
	if shared == "" {
		shared = filepath.Join(t.TempDir(), "note.txt")
		if err := os.WriteFile(shared, []byte("shared"), 0600); err != nil {
			t.Fatal(err)
		}
		var running []*exec.Cmd
		for range 4 {
			command := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
			command.Env = append(os.Environ(), sharedPathEnv+"="+shared)
			output, err := os.Create(filepath.Join(t.TempDir(), "output"))
			if err != nil {
				t.Fatal(err)
			}
			command.Stdout, command.Stderr = output, output
			if err := command.Start(); err != nil {
				t.Fatal(err)
			}
			running = append(running, command)
		}
		for _, command := range running {
			err := command.Wait()
			output := command.Stdout.(*os.File)
			_ = output.Close()
			if err != nil {
				data, _ := os.ReadFile(output.Name())
				t.Errorf("%v\n%s", err, data)
			}
		}
		return
	}
	t.Setenv("SOLOMON_HOME", t.TempDir())
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace", Allowed: []string{shared}})
	for range 10 {
		command := exec.CommandContext(ctx, "cmd.exe", "/d", "/c", "type "+shared+">NUL")
		command.Dir = root
		cleanup, err := isolation.PrepareShell(ctx, command, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		output, err := isolation.CombinedOutput(command)
		cleanup()
		if err != nil {
			t.Fatalf("%v: %s", err, output)
		}
	}
}
