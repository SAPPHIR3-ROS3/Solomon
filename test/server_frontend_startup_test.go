package test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func slowViteForTest(t *testing.T, script string) string {
	t.Helper()
	frontend := prepareDevServerTest(t)
	entry := filepath.Join(frontend, "node_modules", "vite", "bin", "vite.js")
	if err := os.MkdirAll(filepath.Dir(entry), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entry, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	return frontend
}

func TestServerRuntime_answersWhileViteStarts(t *testing.T) {
	frontend := slowViteForTest(t, `const port = process.argv[process.argv.indexOf("--port") + 1];
setTimeout(() => require("http").createServer((q, r) => r.end("slow frontend")).listen(port, "127.0.0.1"), 1200);`)
	started := time.Now()
	server, stop := startServerForTest(t, serverruntime.Options{Mode: "dev", DevDir: frontend})
	defer stop()
	if health := getHealthForTest(t, server.URL); health.GUI != "starting" || time.Since(started) > time.Second {
		t.Fatalf("daemon waited for Vite: gui=%s after %s", health.GUI, time.Since(started))
	}
	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK || string(body) != "slow frontend" {
		t.Fatalf("early page request: %s %q", response.Status, body)
	}
	if health := getHealthForTest(t, server.URL); health.GUI != "ready" {
		t.Fatalf("gui=%s after the page loaded", health.GUI)
	}
}

func TestServerRuntime_reportsViteStartFailure(t *testing.T) {
	frontend := slowViteForTest(t, `setTimeout(() => process.exit(1), 100);`)
	server, stop := startServerForTest(t, serverruntime.Options{Mode: "dev", DevDir: frontend})
	defer stop()
	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(body), "Vite did not become ready") {
		t.Fatalf("failed frontend: %s %q", response.Status, body)
	}
	health := getHealthForTest(t, server.URL)
	if health.GUI != "unavailable" || health.Server.Vite != "stopped" || !health.OK {
		t.Fatalf("health after failure: %#v", health)
	}
}
