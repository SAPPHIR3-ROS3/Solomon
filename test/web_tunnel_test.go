package test

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/test/sockstest"
)

type approvalLog struct {
	mu   sync.Mutex
	urls []string
}

func (l *approvalLog) policy(ctx context.Context, allow bool) context.Context {
	return webaccess.WithPolicy(ctx, "ask", func(_ context.Context, request webaccess.Request, _ string) error {
		l.mu.Lock()
		l.urls = append(l.urls, request.URL)
		l.mu.Unlock()
		if !allow {
			return fmt.Errorf("denied %s", request.URL)
		}
		return nil
	})
}

func (l *approvalLog) contains(url string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, entry := range l.urls {
		if entry == url {
			return true
		}
	}
	return false
}

func TestTunnelLoopbackForwardsTCPAndUDP(t *testing.T) {
	tcpTarget, udpTarget := sockstest.EchoServers(t)
	var approvals approvalLog
	server, err := tunnel.StartLoopback(approvals.policy(context.Background(), true))
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if err := sockstest.TCPEcho(server.Addr(), tcpTarget); err != nil {
		t.Fatal(err)
	}
	if err := sockstest.UDPEcho(server.Addr(), udpTarget); err != nil {
		t.Fatal(err)
	}
	if !approvals.contains("tcp://"+tcpTarget+"/") || !approvals.contains("udp://"+udpTarget+"/") {
		t.Fatalf("missing policy checks: %v", approvals.urls)
	}
}

func TestTunnelDeniesUnapprovedDestinations(t *testing.T) {
	tcpTarget, udpTarget := sockstest.EchoServers(t)
	var approvals approvalLog
	server, err := tunnel.StartLoopback(approvals.policy(context.Background(), false))
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	conn, code, _, err := sockstest.Request(server.Addr(), 1, tcpTarget)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if code != 2 {
		t.Fatalf("denied CONNECT returned reply %d", code)
	}
	if err := sockstest.UDPEcho(server.Addr(), udpTarget); err == nil {
		t.Fatal("denied UDP destination received a reply")
	}
}

func TestTunnelRelayUsesFramedSocket(t *testing.T) {
	tcpTarget, udpTarget := sockstest.EchoServers(t)
	var approvals approvalLog
	dir, err := os.MkdirTemp("", "st")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "tunnel.sock")
	server, err := tunnel.StartUnix(approvals.policy(context.Background(), true), socket)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	relay, err := tunnel.StartRelay(socket)
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	if err := sockstest.TCPEcho(relay.Addr(), tcpTarget); err != nil {
		t.Fatal(err)
	}
	if err := sockstest.UDPEcho(relay.Addr(), udpTarget); err != nil {
		t.Fatal(err)
	}
}

func TestDirectProtocolsDetectNonProxyTools(t *testing.T) {
	var approvals approvalLog
	ctx := approvals.policy(context.Background(), true)
	for command, expected := range map[string]bool{"ping 10.0.0.1": true, "dig example.com": true, "Test-NetConnection devbox": true, "ssh devbox": false, "docker run --network host image": false} {
		approved, err := webbridge.CheckDirectProtocols(ctx, command)
		if err != nil || approved != expected {
			t.Fatalf("%q: approved=%v err=%v", command, approved, err)
		}
	}
	if !approvals.contains("direct://ping/10.0.0.1") {
		t.Fatalf("missing direct approval: %v", approvals.urls)
	}
}

func TestManagedShellTunnel(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("Linux and macOS network isolation integration")
	}
	if targets := os.Getenv("SOLOMON_TEST_TUNNEL_TARGETS"); targets != "" {
		runTunnelChild(t, targets)
		return
	}
	tcpTarget, udpTarget := sockstest.EchoServers(t)
	for _, direct := range []bool{false, true} {
		t.Run("direct="+strconv.FormatBool(direct), func(t *testing.T) {
			var approvals approvalLog
			ctx, cancel := context.WithTimeout(approvals.policy(context.Background(), true), 20*time.Second)
			defer cancel()
			if direct {
				ctx = webbridge.WithDirectApproved(ctx)
			}
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, executable, "-test.run=^TestManagedShellTunnel$", "-test.v")
			cmd.Env = append(os.Environ(), "SOLOMON_TEST_TUNNEL_TARGETS="+tcpTarget+","+udpTarget+","+strconv.FormatBool(direct)+","+strconv.Itoa(os.Getuid()))
			closeIsolation, err := webbridge.Isolate(ctx, cmd)
			if err != nil {
				t.Fatal(err)
			}
			defer closeIsolation()
			output, err := cmd.CombinedOutput()
			if pathErr, ok := err.(*os.PathError); ok && pathErr.Err == syscall.EPERM {
				t.Skip("kernel disallows unprivileged user namespaces")
			}
			if err != nil || !strings.Contains(string(output), "tunnel child passed") {
				t.Fatalf("isolated tunnel child failed: %v\n%s", err, output)
			}
		})
	}
}

func TestSSHWrapperSkipsOuterManagedShell(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("Unix SSH wrappers")
	}
	if _, err := exec.LookPath("ssh"); err != nil {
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "ssh", "-G", "solomon-test-host").CombinedOutput()
	if err != nil || strings.Count(string(output), "web-connect") != 1 {
		t.Fatalf("ssh through nested wrappers: %v\n%.500s", err, output)
	}
}

func runTunnelChild(t *testing.T, targets string) {
	parts := strings.Split(targets, ",")
	tcpTarget, udpTarget, direct, uid := parts[0], parts[1], parts[2] == "true", parts[3]
	if strconv.Itoa(os.Getuid()) != uid {
		t.Fatalf("isolated command runs as uid %d instead of %s", os.Getuid(), uid)
	}
	conn, err := net.DialTimeout("tcp", tcpTarget, 500*time.Millisecond)
	if err == nil {
		conn.Close()
	}
	if direct {
		if err != nil {
			t.Fatalf("approved direct command cannot reach the host network: %v", err)
		}
		fmt.Println("tunnel child passed")
		return
	}
	if err == nil {
		t.Fatal("isolated command reached the host network directly")
	}
	proxy := os.Getenv(tunnel.ProxyEnv)
	if proxy == "" || !strings.HasPrefix(os.Getenv("ALL_PROXY"), "socks5h://") {
		t.Fatalf("missing SOCKS5 environment: %q %q", proxy, os.Getenv("ALL_PROXY"))
	}
	if err := sockstest.TCPEcho(proxy, tcpTarget); err != nil {
		t.Fatal(err)
	}
	if err := sockstest.UDPEcho(proxy, udpTarget); err != nil {
		t.Fatal(err)
	}
	shims := os.Getenv(tunnel.ShimEnv)
	if shims == "" || !strings.HasPrefix(os.Getenv("PATH"), shims+string(os.PathListSeparator)) {
		t.Fatalf("SSH shims are not first in PATH: %q", os.Getenv("PATH"))
	}
	if _, err := exec.LookPath("ssh"); err == nil {
		output, err := exec.Command(filepath.Join(shims, "ssh"), "-G", "solomon-test-host").CombinedOutput()
		if err != nil || !strings.Contains(string(output), "web-connect") || strings.Contains(string(output), "Bad owner") {
			t.Fatalf("ssh through shim: %v\n%s", err, output)
		}
		host, port, _ := net.SplitHostPort(tcpTarget)
		sshCtx, cancelSSH := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancelSSH()
		probe := exec.CommandContext(sshCtx, filepath.Join(shims, "ssh"), "-o", "BatchMode=yes", "-o", "ConnectTimeout=3", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-p", port, host, "true")
		probe.Env = append(os.Environ(), "SHELL=/bin/sh")
		output, _ = probe.CombinedOutput()
		if !strings.Contains(string(output), "kex_") || strings.Contains(string(output), "not found") {
			t.Fatalf("ssh proxy command did not reach the tunnel: %s", output)
		}
	}
	fmt.Println("tunnel child passed")
}
