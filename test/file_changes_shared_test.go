package test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	. "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/filechanges"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func sharedProject(t *testing.T) string {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	root := canonicalTempDir(t)
	if err := exec.Command("git", "init", "--quiet", root).Run(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(SetFileChangeLockWaitForTest(20 * time.Millisecond))
	return root
}

func sharedAgent(root string) (*Env, func() []string) {
	var mu sync.Mutex
	var names []string
	env := &Env{ProjRoot: root, AllowDeferredTools: true, ParentToolName: "orchestrate", CheckpointStageProjAbs: func(string) {},
		RecordFileChanges: func(changes []filechanges.Change, _ []filechanges.Commit) {
			mu.Lock()
			defer mu.Unlock()
			for _, change := range changes {
				names = append(names, change.Name)
			}
		}}
	return env, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(names)
	}
}

func replaceShared(env *Env, path, before, after string) error {
	args, _ := json.Marshal(map[string]any{"path": path, "oldString": before, "newString": after, "intent": "edit a shared file"})
	result, err := Exec(context.Background(), env, "agent", tooling.Invocation{Name: "editFile", Args: args})
	if err != nil {
		return err
	}
	if values, ok := result.(map[string]any); !ok || values["ok"] != true {
		return fmt.Errorf("edit refused: %v", result)
	}
	return nil
}

func holdTracking(t *testing.T, env *Env, command string) func() {
	t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	var holder sync.WaitGroup
	holder.Add(1)
	go func() {
		defer holder.Done()
		if _, err := WithShellChangeTracking(context.Background(), env, command, func() (any, error) {
			close(entered)
			<-release
			return nil, nil
		}); err != nil {
			t.Error(err)
		}
	}()
	<-entered
	return func() {
		close(release)
		holder.Wait()
	}
}

func TestFileChangesKeepEveryEditToASharedFile(t *testing.T) {
	root := sharedProject(t)
	long, _ := sharedAgent(root)
	finish := holdTracking(t, long, "make")
	defer finish()
	const agents = 4
	path := filepath.Join(root, "shared.txt")
	for round := range 20 {
		var text strings.Builder
		for agent := range agents {
			fmt.Fprintf(&text, "slot%d=old\n", agent)
		}
		text.WriteString(strings.Repeat("filler line\n", 3000))
		if err := os.WriteFile(path, []byte(text.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for agent := range agents {
			wg.Add(1)
			go func() {
				defer wg.Done()
				env, _ := sharedAgent(root)
				if err := replaceShared(env, "shared.txt", fmt.Sprintf("slot%d=old", agent), fmt.Sprintf("slot%d=new", agent)); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(got), "=old") {
			t.Fatalf("round %d lost an edit: %.60q", round, got)
		}
	}
}

func TestFileChangesLeaveOutOtherAgents(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell syntax")
	}
	for name, test := range map[string]struct {
		command string
		want    []string
	}{
		"read-only command":  {"go test ./...", nil},
		"command with paths": {"echo own > own.txt", []string{"own.txt"}},
		"unknown command":    {"make", []string{"outside.txt", "own.txt"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := sharedProject(t)
			if err := os.WriteFile(filepath.Join(root, "shared.txt"), []byte("old\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			long, longChanges := sharedAgent(root)
			finish := holdTracking(t, long, test.command)
			other, otherChanges := sharedAgent(root)
			if err := replaceShared(other, "shared.txt", "old", "new"); err != nil {
				t.Error(err)
			}
			for _, file := range []string{"own.txt", "outside.txt"} {
				if err := os.WriteFile(filepath.Join(root, file), []byte("text\n"), 0o600); err != nil {
					t.Error(err)
				}
			}
			finish()
			if got := longChanges(); !slices.Equal(got, test.want) {
				t.Errorf("long command: got %v, want %v", got, test.want)
			}
			if got := otherChanges(); !slices.Equal(got, []string{"shared.txt"}) {
				t.Errorf("other agent: got %v", got)
			}
		})
	}
}

func TestFileChangesReadOnlyCommandDoesNotHoldTheLock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell syntax")
	}
	root := sharedProject(t)
	t.Cleanup(SetFileChangeLockWaitForTest(10 * time.Second))
	long, _ := sharedAgent(root)
	finish := holdTracking(t, long, "go test ./...")
	defer finish()
	env, _ := sharedAgent(root)
	started := time.Now()
	if _, err := WithFileChangeTracking(context.Background(), env, func() (any, error) { return nil, nil }); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(started); waited > 5*time.Second {
		t.Fatalf("waited %s for a read-only command", waited)
	}
}
