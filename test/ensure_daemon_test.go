package test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	servercli "github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

// exec and acp start the daemon when it is off, once, without printing, and
// what they read while it was off is read again.
func TestCommandsStartTheDaemonOnce(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	// Nothing listens on port 1, so no real daemon is found.
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte("server_port = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server.SetDaemonForTest("")
	config.SetSecretBackend(&server.RelayBackend{})
	t.Cleanup(func() {
		config.SetSecretBackend(nil)
		server.SetDaemonForTest("")
	})
	if _, err := config.SecretEntries(t.Context()); !errors.Is(err, config.ErrDaemonOff) {
		t.Fatalf("secrets without a daemon: %v", err)
	}

	state := server.State{PID: 4242, StartedAt: time.Now().UTC().Truncate(time.Second), Home: home, Mode: "normal"}
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			_ = json.NewEncoder(w).Encode(server.Health{OK: true, Server: state})
		case "/__solomon/vault/secrets":
			_ = json.NewEncoder(w).Encode(server.SecretList{Keys: map[string]string{config.WebSearchSecretKey: ""}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer daemon.Close()
	state.URL, state.LocalURL = daemon.URL, daemon.URL

	var starts atomic.Int32
	start := func([]string) (int, error) {
		starts.Add(1)
		return state.PID, server.SaveState(state)
	}
	if err := servercli.EnsureDaemonForTest(t.Context(), false, start); err != nil || starts.Load() != 0 {
		t.Fatalf("without solomonh: %v, %d starts", err, starts.Load())
	}
	refused := errors.New("refused")
	if err := servercli.EnsureDaemonForTest(t.Context(), true, func([]string) (int, error) { return 0, refused }); !errors.Is(err, refused) {
		t.Fatalf("refused launch = %v", err)
	}

	stdout := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	var group sync.WaitGroup
	failures := make(chan error, 6)
	for range 6 {
		group.Go(func() { failures <- servercli.EnsureDaemonForTest(context.Background(), true, start) })
	}
	group.Wait()
	os.Stdout = stdout
	writer.Close()
	printed, _ := io.ReadAll(reader)
	reader.Close()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	if starts.Load() != 1 || len(printed) != 0 {
		t.Fatalf("%d starts, printed %q", starts.Load(), printed)
	}
	if entries, err := config.SecretEntries(t.Context()); err != nil || len(entries) != 1 {
		t.Fatalf("after the start: %v, %v", entries, err)
	}
}

// The daemon starts in the mode of config.toml, as from the terminal.
func TestCommandsKeepTheConfiguredDaemonMode(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	gui := t.TempDir()
	vite := filepath.Join(gui, "node_modules", "vite", "bin", "vite.js")
	if err := os.MkdirAll(filepath.Dir(vite), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(gui, "src"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"package.json", "vite.config.ts", "index.html"} {
		if err := os.WriteFile(filepath.Join(gui, file), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	started := func(settings string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte("server_port = 1\n[server]\n"+settings), 0o600); err != nil {
			t.Fatal(err)
		}
		var got []string
		stop := errors.New("not started")
		if err := servercli.EnsureDaemonForTest(t.Context(), true, func(args []string) (int, error) {
			got = args
			return 0, stop
		}); !errors.Is(err, stop) {
			t.Fatal(err)
		}
		return strings.Join(got, " ")
	}
	development := "dev_mode = true\ndev_directory = '" + gui + "'\n"
	if got := started(development); got != "server run normal" {
		t.Fatalf("without dependencies: %q", got)
	}
	if err := os.WriteFile(vite, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := started(development); !strings.HasPrefix(got, "server run dev ") {
		t.Fatalf("development mode: %q", got)
	}
	if got := started("dev_mode = false\n"); got != "server run normal" {
		t.Fatalf("normal mode: %q", got)
	}
}
