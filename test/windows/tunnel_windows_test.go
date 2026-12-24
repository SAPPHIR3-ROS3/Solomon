package windows_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/test/sockstest"
)

func TestWindowsSandboxTunnel(t *testing.T) {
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
		fmt.Println("sandbox tunnel passed")
		return
	}
	tcpTarget, udpTarget := sockstest.EchoServers(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	root := t.TempDir()
	t.Setenv("SOLOMON_HOME", t.TempDir())
	ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"})
	ctx = webaccess.WithPolicy(ctx, "ask", func(context.Context, webaccess.Request, string) error { return nil })
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestWindowsSandboxTunnel$", "-test.v")
	cmd.Dir = root
	targets := tcpTarget + "," + udpTarget
	close, err := isolation.Prepare(ctx, cmd, false, map[string]string{"SOLOMON_TEST_TUNNEL_TARGETS": targets})
	if err != nil {
		t.Fatal(err)
	}
	defer close()
	out, err := isolation.CombinedOutput(cmd)
	if err != nil || !strings.Contains(string(out), "sandbox tunnel passed") {
		t.Fatalf("sandbox tunnel: %v: %s", err, out)
	}
}

func TestWindowsSSHWrapperSkipsOuterShell(t *testing.T) {
	if _, err := exec.LookPath("ssh.exe"); err != nil {
		t.Skip("requires ssh")
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("PATH")
	for range 2 {
		outer, err := os.MkdirTemp(t.TempDir(), tunnel.ShimDirPattern)
		if err != nil {
			t.Fatal(err)
		}
		if err := tunnel.WriteShims(outer, executable); err != nil {
			t.Fatal(err)
		}
		path = outer + string(os.PathListSeparator) + path
		t.Setenv(tunnel.ShimEnv, outer)
	}
	t.Setenv("PATH", path)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ssh", "-G", "solomon-test-host")
	cmd.WaitDelay = time.Second
	output, err := cmd.CombinedOutput()
	if err != nil || strings.Count(string(output), "web-connect") != 1 {
		t.Fatalf("ssh through nested wrappers: %v\n%.500s", err, output)
	}
}
