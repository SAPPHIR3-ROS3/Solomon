package test

import (
	"net"
	"net/url"
	"os"
	"strconv"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestServerRuntime_devUsesConfiguredServerPortForFallback(t *testing.T) {
	frontend := prepareDevServerTest(t)
	port := occupyConfiguredServerPortForTest(t)

	server, stop := startServerAtAddressForTest(t, serverruntime.Options{Mode: "dev", DevDir: frontend}, "")
	defer stop()

	assertServerPortFallback(t, server, port)
}

func TestServerRuntime_persistsEnvironmentServerPortDuringFallback(t *testing.T) {
	port := occupyConfiguredServerPortForTest(t)

	server, stop := startServerAtAddressForTest(t, serverruntime.Options{}, "")
	defer stop()

	assertServerPortFallback(t, server, port)
}

func assertServerPortFallback(t *testing.T, server serverruntime.State, port int) {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ServerPort != port {
		t.Fatalf("persisted server port = %d, want %d", cfg.ServerPort, port)
	}
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := strconv.Atoi(address.Port())
	if err != nil || actual <= port {
		t.Fatalf("server URL = %q, want fallback above occupied port %d", server.URL, port)
	}
}

func startServerWithRuntimeDefaultAddressForTest(t *testing.T, options serverruntime.Options) (serverruntime.State, func()) {
	t.Helper()
	occupyConfiguredServerPortForTest(t)
	return startServerAtAddressForTest(t, options, "")
}

func occupyConfiguredServerPortForTest(t *testing.T) int {
	t.Helper()
	// Occupy the port on the host the server under test will use.
	host := os.Getenv(config.ServerHostEnv)
	if host == "" {
		host = config.DefaultServerHost
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(host, "0"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	port := listener.Addr().(*net.TCPAddr).Port
	t.Setenv("SOLOMON_SERVER_PORT", strconv.Itoa(port))
	return port
}
func freeServerPortForTest(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}
