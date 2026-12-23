package darwin_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func TestDarwinChild(t *testing.T) {
	for i, arg := range os.Args {
		switch arg {
		case "--signal-child":
			pid, _ := strconv.Atoi(os.Args[i+1])
			if err := syscall.Kill(pid, syscall.SIGCONT); err != nil {
				fmt.Fprintln(os.Stdout, "signal-blocked")
				os.Exit(2)
			}
			os.Exit(0)
		case "--sleep-child":
			fmt.Fprintln(os.Stdout, "sleeping-child")
			time.Sleep(time.Minute)
			os.Exit(0)
		case "--spawn-child":
			executable, _ := os.Executable()
			cmd := exec.Command(executable, "-test.run=^TestDarwinChild$", "--", "--sleep-child")
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Start(); err != nil {
				panic(err)
			}
			fmt.Fprintf(os.Stdout, "child-pid=%d\n", cmd.Process.Pid)
			time.Sleep(time.Minute)
			os.Exit(0)
		case "--read-file-child":
			data, err := os.ReadFile(os.Args[i+1])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			fmt.Fprint(os.Stdout, string(data))
			os.Exit(0)
		case "--socket-child":
			conn, err := net.DialTimeout("tcp", os.Args[i+1], time.Second)
			if err != nil {
				fmt.Fprintln(os.Stdout, "network-blocked")
				os.Exit(2)
			}
			conn.Close()
			os.Exit(0)
		}
	}
}

func TestDarwinNative(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root, private, outside := t.TempDir(), t.TempDir(), t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	userFile := filepath.Join(home, "user.txt")
	t.Setenv("SOLOMON_HOME", private)
	attached := filepath.Join(private, "attached.txt")
	neighbor := filepath.Join(private, "neighbor.txt")
	external := filepath.Join(outside, "external.txt")
	for _, path := range []string{attached, neighbor, external, userFile} {
		if err := os.WriteFile(path, []byte("scoped-content"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(files, program string, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: files, Allowed: []string{attached}})
		cmd := exec.CommandContext(ctx, program, args...)
		cmd.Dir = root
		close, err := isolation.Prepare(ctx, cmd, false)
		if err != nil {
			return "", err
		}
		defer close()
		data, err := isolation.CombinedOutput(cmd)
		return string(data), err
	}
	out, err := run("workspace", "/bin/sh", "-c", "echo workspace-ready > result.txt; cat result.txt")
	if err != nil || !strings.Contains(out, "workspace-ready") {
		t.Fatalf("workspace: %v %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "result.txt")); err != nil {
		t.Fatal(err)
	}
	// Python and shells need the random and standard stream devices.
	out, err = run("workspace", "/bin/bash", "-c", `head -c 4 /dev/urandom >/dev/null && echo to-stderr >/dev/stderr && cat <(echo substituted)`)
	if err != nil || !strings.Contains(out, "to-stderr") || !strings.Contains(out, "substituted") {
		t.Fatalf("devices: %v %s", err, out)
	}
	// Temporary files stay in the directory of the command, not in the one that
	// all applications of the user share.
	out, err = run("workspace", "/bin/bash", "-c", `set -e
for file in "$(mktemp)" "$(mktemp -d)" "$(mktemp -t name)"; do
  case "$file" in "$TMPDIR"/*) echo inside ;; *) echo "outside: $file" ;; esac
done
/bin/bash -c 'cat <<X
document
X'
/bin/zsh -c 'cat <<X
document
X' `)
	if err != nil || strings.Count(out, "inside") != 3 || strings.Count(out, "document") != 2 {
		t.Fatalf("temporary files: %v %s", err, out)
	}
	for _, files := range []string{"none", "workspace", "user", "system"} {
		t.Run(files, func(t *testing.T) {
			for _, path := range []string{attached, neighbor, external, userFile} {
				out, err := run(files, executable, "-test.run=^TestDarwinChild$", "--", "--read-file-child", path)
				allowed := path == attached || path == external && files == "system" || path == userFile && (files == "user" || files == "system")
				if allowed && (err != nil || !strings.Contains(out, "scoped-content")) {
					t.Fatalf("allowed file %s: %v %s", path, err, out)
				}
				if !allowed && (err == nil || strings.Contains(out, "scoped-content")) {
					t.Fatalf("denied file %s: %v %s", path, err, out)
				}
			}
		})
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	out, err = run("workspace", executable, "-test.run=^TestDarwinChild$", "--", "--socket-child", listener.Addr().String())
	if err == nil || !strings.Contains(out, "network-blocked") {
		t.Fatalf("direct network: %v %s", err, out)
	}
}

func TestDarwinProcessBoundary(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	t.Setenv("SOLOMON_HOME", t.TempDir())
	run := func(timeout time.Duration, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"})
		cmd := exec.CommandContext(ctx, executable, append([]string{"-test.run=^TestDarwinChild$", "--"}, args...)...)
		cmd.Dir = root
		close, err := isolation.Prepare(ctx, cmd, false)
		if err != nil {
			return "", err
		}
		defer close()
		out, err := isolation.CombinedOutput(cmd)
		return string(out), err
	}
	out, err := run(15*time.Second, "--signal-child", strconv.Itoa(os.Getpid()))
	if err == nil || !strings.Contains(out, "signal-blocked") {
		t.Fatalf("external process signal: %v %s", err, out)
	}
	started := time.Now()
	out, err = run(2*time.Second, "--spawn-child")
	if err == nil || !strings.Contains(out, "sleeping-child") || time.Since(started) > 8*time.Second {
		t.Fatalf("process group cancellation: %v %s", err, out)
	}
}
