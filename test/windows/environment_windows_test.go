package windows_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func environmentShell(t *testing.T, root, files, command string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: files})
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), "/d", "/c", command)
	cmd.Dir = root
	closeSandbox, err := isolation.Prepare(ctx, cmd, false)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSandbox()
	out, err := isolation.CombinedOutput(cmd)
	if err != nil {
		t.Fatalf("%s: %v\n%s", files, err, out)
	}
	return strings.TrimSpace(strings.ReplaceAll(string(out), "\r", ""))
}

func useTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	for _, key := range []string{"HOME", "HOMEDRIVE", "HOMEPATH", "GIT_CONFIG_GLOBAL", "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestWindowsEnvironment(t *testing.T) {
	home, private, root := useTestHome(t), t.TempDir(), t.TempDir()
	t.Setenv("SOLOMON_HOME", private)
	if err := os.WriteFile(filepath.Join(private, "config.toml"), []byte("[sandbox]\nenvironment = [\"CHOSEN_TOKEN\"]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cargo, programs := filepath.Join(home, ".cargo"), os.Getenv("ProgramFiles")
	if err := os.Mkdir(cargo, 0700); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{"LANG": "it_IT.UTF-8", "TZ": "Europe/Rome", "JAVA_HOME": programs, "CARGO_HOME": cargo, "CHOSEN_TOKEN": "chosen", "OTHER_TOKEN": "other", "SSH_AUTH_SOCK": "agent"} {
		t.Setenv(name, value)
	}
	for files, wantCargo := range map[string]string{"workspace": "", "user": cargo} {
		got := map[string]string{}
		for _, line := range strings.Split(environmentShell(t, root, files, "set"), "\n") {
			name, value, _ := strings.Cut(line, "=")
			got[strings.ToUpper(name)] = value
		}
		for name, want := range map[string]string{"LANG": "it_IT.UTF-8", "TZ": "Europe/Rome", "JAVA_HOME": programs, "CARGO_HOME": wantCargo, "CHOSEN_TOKEN": "chosen", "OTHER_TOKEN": "", "SSH_AUTH_SOCK": ""} {
			if got[name] != want {
				t.Errorf("%s: %s = %q, want %q", files, name, got[name], want)
			}
		}
	}
}

func TestWindowsGitIdentity(t *testing.T) {
	if _, err := exec.LookPath("git.exe"); err != nil {
		t.Skip("requires Git")
	}
	home := useTestHome(t)
	t.Setenv("SOLOMON_HOME", t.TempDir())
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Global\n\temail = global@example.com\n"), 0600); err != nil {
		t.Fatal(err)
	}
	system, err := exec.Command("git", "config", "--system", "--list").Output()
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(system)), "\n")
	const command = "git init -q repo && cd repo && git commit -q --allow-empty -m a && git log -1 --format=%an/%ae && git config user.name Local && git commit -q --allow-empty -m b && git log -1 --format=%an/%ae/%cn && git config --list"
	for _, files := range []string{"workspace", "user"} {
		out := environmentShell(t, t.TempDir(), files, command)
		if !strings.HasPrefix(out, "Global/global@example.com\nLocal/global@example.com/Local\n") {
			t.Errorf("%s: %s", files, out)
		}
		if !strings.Contains(out, strings.TrimSpace(first)) {
			t.Errorf("%s: system configuration %q lost: %s", files, first, out)
		}
	}
}
