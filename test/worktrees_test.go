package test

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/slash"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/project"
)

func TestWorktreeDirectorySlashScopes(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	var output bytes.Buffer
	deps := commands.Deps{Out: &output, ProjHex: "abc123", ProjRoot: home}
	check := func(projectID, want string) {
		t.Helper()
		directory, err := config.WorktreeDirectory(projectID)
		if err != nil || directory != want {
			t.Fatalf("directory for %q = %q, %v; want %q", projectID, directory, err, want)
		}
	}
	check("abc123", filepath.Join(home, "worktrees"))
	if err := slash.Dispatch(deps, `/worktrees "global worktrees"`); err != nil {
		t.Fatal(err)
	}
	if err := slash.Dispatch(deps, `/worktrees project "project worktrees"`); err != nil {
		t.Fatal(err)
	}
	check("", filepath.Join(home, "global worktrees"))
	check("abc123", filepath.Join(home, "project worktrees"))
	check("other", filepath.Join(home, "global worktrees"))
	for _, command := range []string{`/worktrees project unquoted`, `/worktrees "unterminated`} {
		if err := slash.Dispatch(deps, command); err == nil {
			t.Fatalf("accepted malformed command %q", command)
		}
	}
}

func TestCreateWorktreeUsesProjectDirectory(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	root := t.TempDir()
	git := func(directory string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = directory
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, data)
		}
		return strings.TrimSpace(string(data))
	}
	git(root, "init", "-b", "main")
	git(root, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "--allow-empty", "-m", "initial")
	projectID := project.IDHexFromRoot(root)
	destination := filepath.Join(home, "custom")
	if _, err := config.SetWorktreeDirectory(projectID, destination, ""); err != nil {
		t.Fatal(err)
	}
	for _, branch := range []string{"fix-the-worktree-name-now", "fix-the-worktree-name-now2"} {
		worktree, err := project.CreateWorktree(context.Background(), projectID, root, "Fix the worktree name now please")
		if err != nil {
			t.Fatal(err)
		}
		if worktree.Path != filepath.Join(destination, projectID, branch) || worktree.Branch != branch {
			t.Fatalf("unexpected worktree: %+v", worktree)
		}
		if got := git(worktree.Path, "branch", "--show-current"); got != branch {
			t.Fatalf("worktree branch = %q, want %q", got, branch)
		}
	}
	if got := git(root, "branch", "--show-current"); got != "main" {
		t.Fatalf("source checkout moved to %q", got)
	}
}
