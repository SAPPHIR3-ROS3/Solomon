package test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/project"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func worktreeCommand(t *testing.T, backend, root, files, command string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: backend, Root: root, Files: files})
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), "/d", "/c", command)
	}
	cmd.Dir = root
	closeSandbox, err := isolation.PrepareShell(ctx, cmd, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSandbox()
	out, err := isolation.CombinedOutput(cmd)
	return strings.TrimSpace(strings.ReplaceAll(string(out), "\r", "")), err
}

func readCommand(path string) string {
	if runtime.GOOS == "windows" {
		return `type "` + path + `"`
	}
	return "cat '" + path + "'"
}

func worktreeFixture(t *testing.T) (repo programRepository, projectID string) {
	t.Helper()
	repo = newProgramRepository(t)
	t.Setenv("HOME", repo.home)
	t.Setenv("USERPROFILE", repo.home)
	return repo, project.IDHexFromRoot(repo.root)
}

func (r programRepository) worktree(projectID, name string) string {
	r.t.Helper()
	created, err := project.CreateWorktree(context.Background(), projectID, r.root, name)
	if err != nil {
		r.t.Fatal(err)
	}
	return created.Path
}

func checkWorktreeSandbox(t *testing.T, backend string, levels ...string) {
	t.Helper()
	home := os.Getenv("HOME")
	repo, projectID := worktreeFixture(t)
	if backend != "internal" {
		t.Setenv("HOME", home)
	}
	private := os.Getenv("SOLOMON_HOME")
	secret := filepath.Join(private, "secret.txt")
	repo.write(secret, "private-content")
	repo.write("main-only.txt", "main-content")
	root, sibling := repo.worktree(projectID, "first task"), repo.worktree(projectID, "second task")
	repo.write(filepath.Join(sibling, "sibling.txt"), "sibling-content")
	for _, files := range levels {
		message := "from-" + files
		out, err := worktreeCommand(t, backend, root, files, "git status --short && echo "+files+"> created-"+files+".txt && git add created-"+files+".txt && git commit -q -m "+message+" && git log -1 --format=%s/%an")
		if err != nil || out != message+"/Global" {
			t.Errorf("%s: %v: %s", files, err, out)
		}
		if !repo.exists(filepath.Join(root, "created-"+files+".txt")) || repo.git("-C", root, "log", "-1", "--format=%s") != message {
			t.Errorf("%s: the commit is missing on the host", files)
		}
		for path, content := range map[string]string{secret: "private-content", filepath.Join(sibling, "sibling.txt"): "sibling-content"} {
			if out, _ := worktreeCommand(t, backend, root, files, readCommand(path)); strings.Contains(out, content) {
				t.Errorf("%s: %s is visible", files, path)
			}
		}
	}
	if out, _ := worktreeCommand(t, backend, root, "workspace", readCommand(filepath.Join(repo.root, "main-only.txt"))); strings.Contains(out, "main-content") {
		t.Error("the main checkout is visible at the Workspace level")
	}
	if runtime.GOOS == "windows" {
		if out, _ := worktreeCommand(t, backend, root, "workspace", `dir /b "`+filepath.Dir(root)+`"`); !strings.Contains(out, filepath.Base(root)) {
			t.Errorf("Git cannot inspect the directory above the worktree: %s", out)
		}
		if out, _ := worktreeCommand(t, backend, root, "workspace", `dir /b "`+private+`"`); strings.Contains(out, "secret.txt") {
			t.Error("the private home can be listed")
		}
	}
	_, _ = worktreeCommand(t, backend, root, "workspace", "echo changed> "+`"`+secret+`"`)
	if data, err := os.ReadFile(secret); err != nil || string(data) != "private-content" {
		t.Errorf("private state changed: %q, %v", data, err)
	}
}

func TestSandboxWorksInsideSolomonWorktrees(t *testing.T) {
	checkWorktreeSandbox(t, "internal", "workspace", "user")
}

func TestContainersWorkInsideSolomonWorktrees(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("containers use the Linux host's Git configuration")
	}
	for _, backend := range isolation.Available(context.Background()) {
		if backend.Name != "internal" && backend.Available {
			t.Run(backend.Name, func(t *testing.T) { checkWorktreeSandbox(t, backend.Name, "workspace") })
		}
	}
}

func TestSandboxIgnoresForgedWorktreeLinks(t *testing.T) {
	repo, projectID := worktreeFixture(t)
	target := t.TempDir()
	repo.git("init", "-q", target)
	repo.write(filepath.Join(target, ".git", "secret.txt"), "target-content")
	read := func(root string) string {
		out, _ := worktreeCommand(t, "internal", root, "workspace", readCommand(filepath.Join(target, ".git", "secret.txt")))
		return out
	}
	root := t.TempDir()
	repo.write(filepath.Join(root, ".git"), "gitdir: "+filepath.ToSlash(filepath.Join(target, ".git"))+"\n")
	if out := read(root); strings.Contains(out, "target-content") {
		t.Error("a link without a matching worktree entry was trusted")
	}
	root = repo.worktree(projectID, "moved link")
	forged := filepath.Join(root, "worktrees", "forged")
	repo.write(filepath.Join(forged, "commondir"), filepath.ToSlash(filepath.Join(target, ".git"))+"\n")
	repo.write(filepath.Join(forged, "gitdir"), filepath.ToSlash(filepath.Join(root, ".git"))+"\n")
	repo.write(filepath.Join(root, ".git"), "gitdir: "+filepath.ToSlash(forged)+"\n")
	if out := read(root); strings.Contains(out, "target-content") {
		t.Error("a worktree entry inside the workspace was trusted")
	}
}
