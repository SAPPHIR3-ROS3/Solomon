package windows_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"golang.org/x/sys/windows"
)

func TestWindowsProcessChild(t *testing.T) {
	for i, arg := range os.Args {
		switch arg {
		case "--read-file-child":
			data, err := os.ReadFile(os.Args[i+1])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			fmt.Fprint(os.Stdout, string(data))
			os.Exit(0)
		case "--socket-child":
			conn, err := net.DialTimeout("tcp", os.Args[i+1], 2*time.Second)
			if err != nil {
				fmt.Fprintln(os.Stdout, "network-blocked")
				os.Exit(2)
			}
			defer conn.Close()
			fmt.Fprintln(os.Stdout, "network-connected")
			os.Exit(0)
		case "--sleep-child":
			fmt.Fprintln(os.Stdout, "sleeping-child")
			time.Sleep(time.Minute)
			os.Exit(0)
		case "--spawn-child":
			executable, err := os.Executable()
			if err != nil {
				panic(err)
			}
			child := exec.Command(executable, "-test.run=^TestWindowsProcessChild$", "--", "--sleep-child")
			child.Stdin, child.Stdout, child.Stderr = os.Stdin, os.Stdout, os.Stderr
			if err := child.Start(); err != nil {
				panic(err)
			}
			fmt.Fprintf(os.Stdout, "child-pid=%d\n", child.Process.Pid)
			time.Sleep(time.Minute)
			os.Exit(0)
		}
	}
}

func TestWindowsNetworkAndProcessTree(t *testing.T) {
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
		cmd := exec.CommandContext(ctx, executable, append([]string{"-test.run=^TestWindowsProcessChild$", "--"}, args...)...)
		cmd.Dir = root
		close, err := isolation.Prepare(ctx, cmd, false)
		if err != nil {
			return "", err
		}
		defer close()
		out, err := isolation.CombinedOutput(cmd)
		return string(out), err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	out, err := run(10*time.Second, "--socket-child", listener.Addr().String())
	if err == nil || !strings.Contains(out, "network-blocked") {
		t.Fatalf("direct IP network: %v %s", err, out)
	}
	started := time.Now()
	out, err = run(2*time.Second, "--spawn-child")
	if err == nil || !strings.Contains(out, "sleeping-child") || time.Since(started) > 8*time.Second {
		t.Fatalf("process tree cancellation: %v elapsed=%s output=%s", err, time.Since(started), out)
	}
	var pid uint64
	for _, word := range strings.Fields(out) {
		if strings.HasPrefix(word, "child-pid=") {
			pid, err = strconv.ParseUint(strings.TrimPrefix(word, "child-pid="), 10, 32)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if pid == 0 {
		t.Fatal("child process did not start")
	}
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err == nil {
		defer windows.CloseHandle(handle)
		status, err := windows.WaitForSingleObject(handle, 0)
		if err != nil || status != windows.WAIT_OBJECT_0 {
			t.Fatalf("child survived Job cancellation: status=%d err=%v", status, err)
		}
	}
}
