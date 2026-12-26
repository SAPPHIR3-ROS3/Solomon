package test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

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
	if testing.Short() {
		t.Skip("starts a container")
	}
	if err := exec.Command("docker", "image", "inspect", "alpine:latest").Run(); err != nil {
		t.Skip("needs Docker and the alpine:latest image")
	}
	setSolomonHome(t, t.TempDir())
	daemon := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if server.AllowNetworkRequest(w, r) {
			_, _ = io.WriteString(w, "allowed")
		}
	}))
	daemon.Config.ConnContext = guest.ConnContext
	daemon.Start()
	defer daemon.Close()
	output, err := exec.Command("docker", "run", "--rm", "--pull", "never", "--network", "host", "alpine:latest", "wget", "-T", "5", "-qO-", daemon.URL).CombinedOutput()
	if err == nil || !strings.Contains(string(output), "403") {
		t.Fatalf("container: %v %s", err, output)
	}
	response, err := http.Get(daemon.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if body, _ := io.ReadAll(response.Body); string(body) != "allowed" {
		t.Fatalf("program of the user: %d %s", response.StatusCode, body)
	}
}
