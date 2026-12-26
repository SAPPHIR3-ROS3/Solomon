package test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/guest"
)

func TestGuestConnectionClient(t *testing.T) {
	address := os.Getenv("SOLOMON_TEST_GUEST_URL")
	if address == "" {
		t.Skip("runs as the client of TestGuestConnectionsAreRefused")
	}
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", address)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	t.Logf("status %d: %s", response.StatusCode, body)
}

func TestGuestConnectionsAreRefused(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	// While a program with the name of a hypervisor waits on its connection,
	// the connections of other programs stay allowed.
	refused, release := make(chan struct{}), make(chan struct{})
	daemon := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if server.AllowNetworkRequest(w, r) {
			_, _ = io.WriteString(w, "allowed")
			return
		}
		close(refused)
		<-release
	}))
	daemon.Config.ConnContext = guest.ConnContext
	daemon.Start()
	defer daemon.Close()

	command, output := guestClient(t, daemon.URL)
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- command.Wait() }()
	select {
	case <-refused:
	case err := <-exited:
		close(release)
		t.Fatalf("the daemon answered a virtual machine: %v %s", err, output.String())
	}
	response, err := http.Get(daemon.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	close(release)
	if err := <-exited; err != nil {
		t.Fatalf("client: %v %s", err, output.String())
	}
	if response.StatusCode != http.StatusOK || string(body) != "allowed" {
		t.Fatalf("program of the user: %d %s", response.StatusCode, body)
	}
	if !strings.Contains(output.String(), "status 403: "+guest.ErrRefused.Error()) {
		t.Fatal(output.String())
	}
}

func guestClient(t *testing.T, address string) (*exec.Cmd, *strings.Builder) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	hypervisor := filepath.Join(t.TempDir(), "qemu-system-x86_64")
	if runtime.GOOS == "windows" {
		hypervisor += ".exe"
	}
	if err := os.Link(self, hypervisor); err != nil {
		data, err := os.ReadFile(self)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(hypervisor, data, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	command := exec.Command(hypervisor, "-test.run=^TestGuestConnectionClient$", "-test.v")
	command.Env = append(os.Environ(), "SOLOMON_TEST_GUEST_URL="+address)
	output := &strings.Builder{}
	command.Stdout, command.Stderr = output, output
	return command, output
}
