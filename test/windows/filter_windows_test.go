package windows_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/wfp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/test/sockstest"
	"golang.org/x/sys/windows"
)

const (
	filterTCPTarget = "1.1.1.1:443"
	filterUDPTarget = "1.1.1.1:53"
)

var dnsQuery = []byte{0x12, 0x34, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 7, 'e', 'x', 'a', 'm', 'p', 'l', 'e', 3, 'c', 'o', 'm', 0, 0, 1, 0, 1}

func directTCP() error {
	conn, err := net.DialTimeout("tcp", filterTCPTarget, 3*time.Second)
	if err == nil {
		conn.Close()
	}
	return err
}

func directUDP() error {
	conn, err := net.Dial("udp", filterUDPTarget)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write(dnsQuery); err != nil {
		return err
	}
	_, err = conn.Read(make([]byte, 512))
	return err
}

func tunnelUDP(proxy string) error {
	_, err := sockstest.Datagram(proxy, filterUDPTarget, dnsQuery)
	return err
}

func tunnelTCP(proxy string) error {
	conn, err := sockstest.Connect(proxy, filterTCPTarget)
	if err == nil {
		conn.Close()
	}
	return err
}

func runFilterChild(t *testing.T, stage string) {
	if err := directTCP(); err == nil {
		t.Fatalf("%s reached %s directly", stage, filterTCPTarget)
	}
	if err := directUDP(); err == nil {
		t.Fatalf("%s received a direct UDP reply", stage)
	}
	proxy := os.Getenv(tunnel.ProxyEnv)
	if err := tunnelTCP(proxy); err != nil {
		t.Fatalf("%s TCP tunnel: %v", stage, err)
	}
	if err := tunnelUDP(proxy); err != nil {
		t.Fatalf("%s UDP tunnel: %v", stage, err)
	}
	if data, err := os.ReadFile(os.Getenv("SOLOMON_TEST_FILTER_FILE")); err != nil || string(data) != "user-file" {
		t.Fatalf("%s cannot read user files: %v", stage, err)
	}
	if stage == "child" {
		output, err := exec.Command(os.Args[0], "-test.run=^TestWindowsHostFilter$", "-test.v").CombinedOutput()
		if err != nil || !strings.Contains(string(output), "filter grandchild passed") {
			t.Fatalf("grandchild: %v\n%s", err, output)
		}
		shim := filepath.Join(os.Getenv(tunnel.ShimEnv), "ssh.cmd")
		output, err = exec.Command("cmd.exe", "/c", shim, "-G", "solomon-test-host").CombinedOutput()
		if err != nil || !strings.Contains(string(output), "web-connect") {
			t.Fatalf("ssh shim: %v\n%s", err, output)
		}
	}
	fmt.Printf("filter %s passed\n", stage)
}

func TestWindowsHostFilter(t *testing.T) {
	if stage := os.Getenv("SOLOMON_TEST_FILTER_STAGE"); stage != "" {
		os.Setenv("SOLOMON_TEST_FILTER_STAGE", "grandchild")
		runFilterChild(t, stage)
		return
	}
	startFilterService(t)
	if directTCP() != nil || directUDP() != nil {
		t.Skip("requires direct Internet access to " + filterTCPTarget)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	file := filepath.Join(t.TempDir(), "user-file.txt")
	if err := os.WriteFile(file, []byte("user-file"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx = webaccess.WithPolicy(ctx, "ask", func(context.Context, webaccess.Request, string) error { return nil })
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsHostFilter$", "-test.v")
	cmd.Env = append(os.Environ(), "SOLOMON_TEST_FILTER_STAGE=child", "SOLOMON_TEST_FILTER_FILE="+file)
	closeIsolation, err := webbridge.Isolate(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer closeIsolation()
	if err := directTCP(); err != nil {
		t.Fatalf("the filter blocked an unmanaged process: %v", err)
	}
	if err := directUDP(); err != nil {
		t.Fatalf("the filter blocked unmanaged UDP: %v", err)
	}
	output, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "filter child passed") {
		t.Fatalf("managed child: %v\n%s", err, output)
	}
	closeIsolation()
	if err := directTCP(); err != nil {
		t.Fatalf("filters remained after the command: %v", err)
	}
}

func startFilterService(t *testing.T) {
	t.Helper()
	if !agentpermissions.IsAdministrator() {
		t.Skip("requires an elevated administrator session for the WFP service")
	}
	pipe := `\\.\pipe\solomon-wfp-test-` + strconv.Itoa(os.Getpid()) + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	t.Setenv("SOLOMON_WFP_PIPE", pipe)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	service := make(chan error, 1)
	go func() { service <- wfp.RunService(ctx) }()
	waitForFilterService(t, service, pipe)
}

func waitForFilterService(t *testing.T, service chan error, pipe string) {
	t.Helper()
	name, _ := windows.UTF16PtrFromString(pipe)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-service:
			t.Fatalf("WFP service stopped: %v", err)
		default:
		}
		if handle, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0); err == nil {
			_ = windows.CloseHandle(handle)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("WFP service did not start")
}
