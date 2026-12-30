package test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/guest"
)

func TestContainerCgroups(t *testing.T) {
	id := strings.Repeat("0123456789abcdef", 4)
	for path, want := range map[string]string{
		"/": "",
		"/user.slice/user-1000.slice/user@1000.service/app.slice/app-flatpak-org.mozilla.firefox-1.scope": "",
		"/system.slice/docker.service":                                "",
		"/system.slice/tailscaled.service":                            "",
		"/system.slice/docker-" + id + ".scope":                       "/system.slice/docker-" + id + ".scope",
		"/system.slice/docker-" + id + ".scope/init":                  "/system.slice/docker-" + id + ".scope",
		"/docker/" + id:                                               "/docker/" + id,
		"/user.slice/user.slice/libpod-" + id + ".scope/container":    "/user.slice/user.slice/libpod-" + id + ".scope",
		"/system.slice/docker.service/buildkit/x8sl2":                 "/system.slice/docker.service/buildkit",
		"/lxc.payload.box/system.slice":                               "/lxc.payload.box",
		"/system.slice/system.slice:docker:npn5v8lzcajpkv6xgype5zqe4": "/system.slice/system.slice:docker:npn5v8lzcajpkv6xgype5zqe4",
	} {
		if got := guest.Container(path); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
}

func TestContainerOnTheHostNetworkIsRefused(t *testing.T) {
	if os.Getenv("SOLOMON_TEST_CONTAINER_SERVER") == "1" {
		serveContainerTest(t, true)
		return
	}
	if testing.Short() {
		t.Skip("starts a container")
	}
	if err := exec.Command("docker", "image", "inspect", "alpine:latest").Run(); err != nil {
		t.Skip("needs Docker and the alpine:latest image")
	}
	const namespace = "/proc/self/ns/net"
	own, err := os.Readlink(namespace)
	if err != nil {
		t.Fatal(err)
	}
	host, err := exec.Command("docker", "run", "--rm", "--pull", "never", "--network", "host", "alpine:latest", "readlink", namespace).CombinedOutput()
	if err != nil {
		t.Fatalf("container: %v %s", err, host)
	}
	if got := strings.TrimSpace(string(host)); got != own {
		t.Logf("separate networks (%s vs %s): running the server on Docker's host network", own, got)
		testDockerHost(t)
		return
	}
	serveContainerTest(t, false)
}

func serveContainerTest(t *testing.T, sibling bool) {
	done := make(chan struct{}, 1)
	setSolomonHome(t, t.TempDir())
	daemon := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if server.AllowNetworkRequest(w, r) {
			_, _ = io.WriteString(w, "allowed")
			return
		}
		select {
		case done <- struct{}{}:
		default:
		}
	}))
	daemon.Config.ConnContext = guest.ConnContext
	daemon.Start()
	defer daemon.Close()
	if sibling {
		fmt.Println(daemon.URL)
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Fatal("no refused request")
		}
	} else {
		checkContainerRefused(t, daemon.URL)
	}
	response, err := http.Get(daemon.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if body, _ := io.ReadAll(response.Body); response.StatusCode != http.StatusOK || string(body) != "allowed" {
		t.Fatalf("program of the user: %d %s", response.StatusCode, body)
	}
}

func checkContainerRefused(t *testing.T, url string) {
	t.Helper()
	output, err := exec.Command("docker", "run", "--rm", "--pull", "never", "--network", "host", "alpine:latest", "wget", "-T", "5", "-qO-", url).CombinedOutput()
	if err == nil || !strings.Contains(string(output), "403") {
		t.Fatalf("container: %v %s", err, output)
	}
}

func testDockerHost(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command("docker", "create", "--pull", "never", "--network", "host", "--cgroupns", "host",
		"-e", "SOLOMON_TEST_CONTAINER_SERVER=1", "alpine:latest", "/tmp/server.test", "-test.run=^TestContainerOnTheHostNetworkIsRefused$").Output()
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(string(output))
	defer func() {
		if out, err := exec.Command("docker", "rm", "-f", id).CombinedOutput(); err != nil {
			t.Errorf("cleanup: %v %s", err, out)
		}
	}()
	if out, err := exec.Command("docker", "cp", binary, id+":/tmp/server.test").CombinedOutput(); err != nil {
		t.Fatalf("copy server: %v %s", err, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "start", "-a", id)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(stdout)
	defer func() {
		rest, err := io.ReadAll(reader)
		if err != nil {
			t.Error(err)
		}
		if err := cmd.Wait(); err != nil || !strings.Contains(string(rest), "PASS") {
			t.Errorf("server: %v %s", err, rest)
		}
	}()
	url, err := reader.ReadString('\n')
	if err != nil || !strings.HasPrefix(url, "http://127.0.0.1:") {
		t.Fatalf("server URL: %v %q", err, url)
	}
	checkContainerRefused(t, strings.TrimSpace(url))
}
