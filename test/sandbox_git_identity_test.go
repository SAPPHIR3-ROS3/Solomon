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
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func sandboxGitRepo(t *testing.T, config map[string]string) string {
	t.Helper()
	root := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	for key, value := range config {
		run("config", "--local", key, value)
	}
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("content"), 0600); err != nil {
		t.Fatal(err)
	}
	return root
}

func sandboxGitCommit(t *testing.T, root string) ([]byte, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"})
	cmd := exec.CommandContext(ctx, "/bin/sh", "-ec", "git add file && git commit -qm sandboxed && git log -1 --format='%an <%ae>|%cn <%ce>'")
	cmd.Dir = root
	close, err := isolation.Prepare(ctx, cmd, false, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	defer close()
	return cmd.CombinedOutput()
}

func requireSandboxGit(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("Linux sandbox integration")
	}
	for _, binary := range []string{"bwrap", "git"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s unavailable", binary)
		}
	}
}

func TestSandboxGitCommitsUseHostIdentity(t *testing.T) {
	requireSandboxGit(t)
	global := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, []byte("[user]\n\tname = Sandbox Tester\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := sandboxGitRepo(t, map[string]string{"user.email": "tester@example.com"})
	out, err := sandboxGitCommit(t, root)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != "Sandbox Tester <tester@example.com>|Sandbox Tester <tester@example.com>" {
		t.Fatalf("identity %q", got)
	}
}

func TestSandboxGitCommitsNeverGuessTheAccountName(t *testing.T) {
	requireSandboxGit(t)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := sandboxGitRepo(t, map[string]string{"user.email": "tester@example.com"})
	out, err := sandboxGitCommit(t, root)
	if err == nil {
		t.Fatalf("commit without a configured name succeeded: %s", out)
	}
	if !strings.Contains(string(out), "auto-detection is disabled") {
		t.Fatalf("unexpected failure: %s", out)
	}
}

func TestSandboxGitAlwaysHasAnIdentityAndKeepsEachRepository(t *testing.T) {
	requireSandboxGit(t)
	home, custom := t.TempDir(), filepath.Join(t.TempDir(), "custom")
	config := "[user]\n\tname = Global \\\"Quoted\\\" # tag\n\temail = global@example.com\n"
	config = strings.Replace(config, "Global", "\"Global", 1)
	config = strings.Replace(config, "# tag", "# tag\"", 1)
	for _, path := range []string{filepath.Join(home, ".gitconfig"), custom} {
		if err := os.WriteFile(path, []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	clearGitIdentityEnvironment(t)
	const global = `Global "Quoted" # tag <global@example.com>`
	command := "git add file && git commit -qm first && git log -1 --format='%an <%ae>' && git init -q other && cd other && git commit -q --allow-empty -m second && git log -1 --format='%an <%ae>' && git config user.name Local && git commit -q --allow-empty -m third && git log -1 --format='%an <%ae>|%cn'"
	want := global + "\n" + global + "\nLocal <global@example.com>|Local"
	for _, source := range []string{"home", "custom", "environment"} {
		for _, files := range []string{"workspace", "user", "system"} {
			t.Run(source+"/"+files, func(t *testing.T) {
				t.Setenv("GIT_CONFIG_GLOBAL", custom)
				switch source {
				case "home":
					if err := os.Unsetenv("GIT_CONFIG_GLOBAL"); err != nil {
						t.Fatal(err)
					}
				case "environment":
					t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
					t.Setenv("GIT_AUTHOR_NAME", `Global "Quoted" # tag`)
					t.Setenv("GIT_AUTHOR_EMAIL", "global@example.com")
				}
				if out := sandboxShell(t, sandboxGitRepo(t, nil), files, command); out != want {
					t.Fatalf("identities %q, want %q", out, want)
				}
			})
		}
	}
}
