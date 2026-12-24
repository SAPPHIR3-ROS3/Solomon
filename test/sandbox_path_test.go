package test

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

func sandboxShell(t *testing.T, root, files, command string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: files})
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.Dir = root
	close, err := isolation.Prepare(ctx, cmd, false, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	defer close()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestSandboxPathFollowsHostWithinFilesAccess(t *testing.T) {
	requireSandboxGit(t)
	base := t.TempDir()
	home, root, outside := filepath.Join(base, "home"), filepath.Join(base, "project"), filepath.Join(base, "outside")
	private := filepath.Join(home, ".solomon")
	bin, hidden, toolchain := filepath.Join(home, "bin"), filepath.Join(private, "bin"), filepath.Join(home, "toolchain")
	for _, dir := range []string{bin, hidden, toolchain, root, outside} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(toolchain, "git"), []byte("#!/bin/sh\necho host-tool\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(toolchain, "git"), filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	escape := filepath.Join(home, "escape")
	if err := os.Symlink(outside, escape); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("SOLOMON_HOME", private)
	t.Setenv("PATH", strings.Join([]string{bin, "relative", "", hidden, outside, escape, filepath.Join(home, "missing"), bin, os.Getenv("PATH")}, ":"))

	if out := sandboxShell(t, root, "user", "git; echo $PATH"); !strings.HasPrefix(out, "host-tool\n") {
		t.Fatalf("host tool order lost: %s", out)
	} else {
		dirs := strings.Split(strings.SplitN(out, "\n", 2)[1], ":")
		if dirs[0] != "/tmp/solomon-tools" || dirs[1] != bin {
			t.Fatalf("PATH starts with %v", dirs)
		}
		seen := map[string]int{}
		for _, dir := range dirs {
			seen[dir]++
		}
		if seen[bin] != 1 || seen["/usr/bin"] != 1 {
			t.Fatalf("duplicated or missing entries: %v", dirs)
		}
		for _, dir := range []string{"", "relative", hidden, outside, escape, filepath.Join(home, "missing")} {
			if seen[dir] != 0 {
				t.Fatalf("PATH exposes %q: %v", dir, dirs)
			}
		}
	}

	for _, files := range []string{"workspace", "none"} {
		if out := sandboxShell(t, "/usr", files, "echo $PATH"); strings.Contains(out, base) {
			t.Fatalf("%s access lists home directories: %s", files, out)
		}
	}
}
