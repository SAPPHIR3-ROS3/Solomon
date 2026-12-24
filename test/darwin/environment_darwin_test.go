package darwin_test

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
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: files})
	cmd := exec.CommandContext(ctx, "/bin/bash", "-c", command)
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
	return strings.TrimSpace(string(out))
}

func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestDarwinEnvironment(t *testing.T) {
	home, private, root := realTempDir(t), realTempDir(t), realTempDir(t)
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		filepath.Join(private, "config.toml"): "[sandbox]\nenvironment = [\"CHOSEN_TOKEN\"]\n",
		filepath.Join(bin, "home-tool"):       "#!/bin/sh\necho host-tool\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, value := range map[string]string{
		"HOME": home, "SOLOMON_HOME": private, "PATH": bin + ":relative:" + os.Getenv("PATH"), "LANG": "it_IT.UTF-8", "TZ": "Europe/Rome",
		"CARGO_HOME": bin, "JAVA_HOME": "/usr/lib", "CHOSEN_TOKEN": "chosen", "OTHER_TOKEN": "other", "SSH_AUTH_SOCK": "/tmp/agent",
	} {
		t.Setenv(name, value)
	}
	const command = `echo "$LANG|$TZ|$JAVA_HOME|$CHOSEN_TOKEN|$OTHER_TOKEN|$SSH_AUTH_SOCK|$CARGO_HOME"`
	const common = "it_IT.UTF-8|Europe/Rome|/usr/lib|chosen|||"
	if out := environmentShell(t, root, "workspace", command+`; echo ":$PATH:"`); !strings.HasPrefix(out, common+"\n") || strings.Contains(out, home) || strings.Contains(out, "relative") || !strings.Contains(out, ":/usr/bin:") {
		t.Errorf("workspace: %s", out)
	}
	for _, files := range []string{"user", "system"} {
		if out := environmentShell(t, root, files, command+"; home-tool"); out != common+bin+"\nhost-tool" {
			t.Errorf("%s: %s", files, out)
		}
	}
}

func TestDarwinGitIdentity(t *testing.T) {
	home := realTempDir(t)
	t.Setenv("HOME", home)
	t.Setenv("SOLOMON_HOME", realTempDir(t))
	for _, key := range []string{"GIT_CONFIG_GLOBAL", "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("git", "version").CombinedOutput(); err != nil {
		t.Skipf("requires Git: %s", out)
	}
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Global\n\temail = global@example.com\n"), 0600); err != nil {
		t.Fatal(err)
	}
	const command = "git init -q repo && cd repo && git commit -q --allow-empty -m a && git log -1 --format='%an <%ae>' && git config user.name Local && git commit -q --allow-empty -m b && git log -1 --format='%an <%ae>|%cn'"
	for _, files := range []string{"workspace", "user", "system"} {
		if out := environmentShell(t, realTempDir(t), files, command); out != "Global <global@example.com>\nLocal <global@example.com>|Local" {
			t.Errorf("%s: %s", files, out)
		}
	}
}
