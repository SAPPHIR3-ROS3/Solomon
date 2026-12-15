package darwin_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/test/sockstest"
)

func TestMain(m *testing.M) {
	if len(os.Args) >= 2 && os.Args[1] == "web-ssh" {
		os.Exit(tunnel.RunSSH(os.Args[2:]))
	}
	if len(os.Args) >= 2 && os.Args[1] == "web-connect" {
		if err := tunnel.RunConnect(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestDarwinSandboxTunnel(t *testing.T) {
	if targets := os.Getenv("SOLOMON_TEST_TUNNEL_TARGETS"); targets != "" {
		tcpTarget, udpTarget, _ := strings.Cut(targets, ",")
		if conn, err := net.DialTimeout("tcp", tcpTarget, time.Second); err == nil {
			conn.Close()
			t.Fatal("sandbox reached the host loopback directly")
		}
		proxy := os.Getenv(tunnel.ProxyEnv)
		if err := sockstest.TCPEcho(proxy, tcpTarget); err != nil {
			t.Fatal(err)
		}
		if err := sockstest.UDPEcho(proxy, udpTarget); err != nil {
			t.Fatal(err)
		}
		shims := os.Getenv(tunnel.ShimEnv)
		if !strings.HasPrefix(os.Getenv("PATH"), shims+":") {
			t.Fatalf("SSH shims are not first in PATH: %q", os.Getenv("PATH"))
		}
		output, err := exec.Command(filepath.Join(shims, "ssh"), "-G", "solomon-test-host").CombinedOutput()
		if err != nil || !strings.Contains(string(output), "web-connect") {
			t.Fatalf("ssh through shim: %v\n%s", err, output)
		}
		fmt.Println("sandbox tunnel passed")
		return
	}
	tcpTarget, udpTarget := sockstest.EchoServers(t)
	for _, direct := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		root := t.TempDir()
		t.Setenv("SOLOMON_HOME", t.TempDir())
		ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"})
		ctx = webaccess.WithPolicy(ctx, "ask", func(context.Context, webaccess.Request, string) error { return nil })
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, executable, "-test.run=^TestDarwinSandboxTunnel$", "-test.v")
		cmd.Dir = root
		environment := map[string]string{"SOLOMON_TEST_TUNNEL_TARGETS": tcpTarget + "," + udpTarget}
		if direct {
			ctx = webbridge.WithDirectApproved(ctx)
			cmd = exec.CommandContext(ctx, "/bin/sh", "-c", "/usr/bin/nc -z -G 2 "+strings.Replace(tcpTarget, ":", " ", 1)+" && echo direct-ok")
			cmd.Dir = root
			environment = nil
		}
		close, err := isolation.Prepare(ctx, cmd, false, environment)
		if err != nil {
			t.Fatal(err)
		}
		out, err := isolation.CombinedOutput(cmd)
		close()
		expected := "sandbox tunnel passed"
		if direct {
			expected = "direct-ok"
		}
		if err != nil || !strings.Contains(string(out), expected) {
			t.Fatalf("direct=%v: %v: %s", direct, err, out)
		}
	}
}
