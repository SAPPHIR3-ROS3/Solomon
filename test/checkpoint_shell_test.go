package test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

const incompleteUndo = "some shell commands may not have been undone completely"

func (c *editsChat) shell(command string) int {
	c.Helper()
	seq := c.message()
	env := c.r.ToolEnvForInvocationForTest(tooling.Invocation{Name: "orchestrate", ToolCallID: "call", CheckpointSeq: seq})
	env.AllowDeferredTools, env.ParentToolName = true, "orchestrate"
	args, _ := json.Marshal(map[string]any{"command": command, "intent": "run"})
	result, err := tools.Exec(c.Context(), env, "agent", tooling.Invocation{Name: "shell", Args: args})
	if err != nil {
		c.Fatal(err)
	}
	if values := result.(map[string]any); values["exit"] != 0 {
		c.Fatalf("%s: %v", command, values)
	}
	return seq
}

func requirePOSIXShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("recognised commands use the syntax of a POSIX shell")
	}
}

func TestGotoAndRewindUndoRecognisedShellCommands(t *testing.T) {
	requirePOSIXShell(t)
	for _, command := range []string{"goto", "rewind"} {
		t.Run(command, func(t *testing.T) {
			c := newEditsChat(t, 0)
			c.write("b.txt", "line one\nline two\n")
			c.write("gone.sh", "#!/bin/sh\n")
			if err := os.Chmod(filepath.Join(c.root, "gone.sh"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(c.root, "dir", "deep"), 0o755); err != nil {
				t.Fatal(err)
			}
			c.write("dir/deep/kept.txt", "deep")
			start := c.message()
			c.shell("mv a.txt moved.txt")
			c.shell("sed -i.bak 's/one/1/' b.txt && rm b.txt.bak")
			c.shell("rm gone.sh && rm -rf dir")
			c.shell("echo created > created.txt; echo more >> created.txt")
			c.want("moved.txt", "original")
			c.want("created.txt", "created\nmore\n")
			c.want("a.txt", "")
			c.jump(command, fmt.Sprintf("%d", start))
			c.want("a.txt", "original")
			c.want("moved.txt", "")
			c.want("b.txt", "line one\nline two\n")
			c.want("b.txt.bak", "")
			c.want("dir/deep/kept.txt", "deep")
			c.want("created.txt", "")
			c.want("gone.sh", "#!/bin/sh\n")
			if info, err := os.Stat(filepath.Join(c.root, "gone.sh")); err != nil || info.Mode().Perm() != 0o755 {
				t.Fatalf("the restored script lost its mode: %v %v", info.Mode(), err)
			}
			if strings.Contains(c.out.String(), incompleteUndo) {
				t.Fatalf("recognised commands were reported as incomplete: %s", c.out)
			}
		})
	}
}

func TestGotoWarnsAboutUnrecognisedShellCommands(t *testing.T) {
	requirePOSIXShell(t)
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	c := newEditsChat(t, 0)
	start := c.message()
	c.shell(`python3 -c "print('reads only')"`)
	c.jump("goto", fmt.Sprintf("%d", start))
	if strings.Contains(c.out.String(), incompleteUndo) {
		t.Fatalf("a command that changed nothing was reported: %s", c.out)
	}
	start = c.message()
	c.shell(`python3 -c "open('hidden'+'.txt','w').write('x')"`)
	c.jump("goto", fmt.Sprintf("%da", start))
	if strings.Count(c.out.String(), incompleteUndo) != 1 {
		t.Fatalf("missing warning: %s", c.out)
	}
}

func TestGotoWarnsAboutFilesACommandDoesNotName(t *testing.T) {
	requirePOSIXShell(t)
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not installed")
	}
	c := newEditsChat(t, 0)
	start := c.message()
	c.shell(`python3 -c "open('hidden'+'.txt','w').write('x')" > named.txt`)
	c.jump("goto", fmt.Sprintf("%d", start))
	c.want("named.txt", "")
	if strings.Count(c.out.String(), incompleteUndo) != 1 {
		t.Fatalf("missing warning: %s", c.out)
	}
}

func TestGotoMovesForwardOverShellCommands(t *testing.T) {
	requirePOSIXShell(t)
	c := newEditsChat(t, 0)
	start := c.message()
	end := c.shell("rm a.txt")
	c.jump("goto", fmt.Sprintf("%d", start))
	c.want("a.txt", "original")
	c.jump("goto", fmt.Sprintf("%d", end))
	c.want("a.txt", "")
}
