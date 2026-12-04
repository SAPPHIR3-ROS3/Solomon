package test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func readFileArgs(path string) []byte {
	raw, err := json.Marshal(map[string]string{"path": path, "intent": "Read a file"})
	if err != nil {
		panic(err)
	}
	return raw
}

func TestFileAccessWorkspaceKeepsReadsInsideProject(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "inside.txt"), []byte("inside"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := &agenttools.Env{ProjRoot: root, FileAccess: agenttools.FileAccessWorkspace}
	if _, err := execDeferredToolForTest(env, tooling.Invocation{Name: "readFile", Args: readFileArgs("inside.txt")}); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(root), "solomon-path-jail-outside.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })
	if _, err := execDeferredToolForTest(env, tooling.Invocation{Name: "readFile", Args: readFileArgs("../solomon-path-jail-outside.txt")}); err == nil {
		t.Fatal("expected a path outside the workspace to be rejected")
	}
}

func TestFileAccessRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secret, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	env := &agenttools.Env{ProjRoot: root, FileAccess: agenttools.FileAccessWorkspace}
	if _, err := execDeferredToolForTest(env, tooling.Invocation{Name: "readFile", Args: readFileArgs("escape")}); err == nil {
		t.Fatal("expected a symlink out of the workspace to be rejected")
	}
}

func TestFileAccessNoneAllowsOnlyAttachedFiles(t *testing.T) {
	root := t.TempDir()
	attached := filepath.Join(root, "attached.txt")
	other := filepath.Join(root, "other.txt")
	if err := os.WriteFile(attached, []byte("attached"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := &agenttools.Env{ProjRoot: root, FileAccess: agenttools.FileAccessNone, AllowedPaths: []string{attached}}
	if _, err := execDeferredToolForTest(env, tooling.Invocation{Name: "readFile", Args: readFileArgs("attached.txt")}); err != nil {
		t.Fatal(err)
	}
	if _, err := execDeferredToolForTest(env, tooling.Invocation{Name: "readFile", Args: readFileArgs("other.txt")}); err == nil {
		t.Fatal("expected an unattached file to be rejected")
	}
}

func TestFileAccessSystemAllowsPathsOutsideWorkspace(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "system.txt")
	if err := os.WriteFile(outside, []byte("system"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := &agenttools.Env{ProjRoot: root, FileAccess: agenttools.FileAccessSystem}
	if _, err := execDeferredToolForTest(env, tooling.Invocation{Name: "readFile", Args: readFileArgs(outside)}); err != nil {
		t.Fatal(err)
	}
}

func TestFileAccessSystemDeletesSymlinkWithoutDeletingTarget(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "target.txt")
	if err := os.WriteFile(target, []byte("target"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	env := &agenttools.Env{ProjRoot: root, FileAccess: agenttools.FileAccessSystem}
	args := []byte(`{"path":"link","intent":"Remove the link","delete":true}`)
	if _, err := execDeferredToolForTest(env, tooling.Invocation{Name: "editFile", Args: args}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("expected the link to be removed, got %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("expected the target to remain: %v", err)
	}
}

func TestFileAccessUserAllowsHomeAndRejectsElsewhere(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(home, ".solomon-path-jail-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	note := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(note, []byte("home"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := &agenttools.Env{ProjRoot: t.TempDir(), FileAccess: agenttools.FileAccessUser}
	if _, err := execDeferredToolForTest(env, tooling.Invocation{Name: "readFile", Args: readFileArgs(note)}); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "elsewhere.txt")
	if err := os.WriteFile(outside, []byte("elsewhere"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := execDeferredToolForTest(env, tooling.Invocation{Name: "readFile", Args: readFileArgs(outside)}); err == nil {
		t.Fatal("expected a path outside the workspace and home to be rejected")
	}
}
