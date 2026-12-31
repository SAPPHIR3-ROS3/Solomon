package test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	sandboxworker "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/worker"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/speech"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sshclient"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vectors"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/video"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/test/wfptest"
)

func setSolomonHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("SOLOMON_HOME", home)
	t.Cleanup(func() {
		if err := database.ReleaseDataPool(home); err != nil {
			t.Error(err)
		}
		if err := logging.ReleaseLogDatabase(home); err != nil {
			t.Error(err)
		}
	})
}

func TestMain(m *testing.M) {
	// Also applies to the helper children dispatched below.
	tunnel.UseLoopbackUDPRelayForTest()
	if sshclient.AskpassRequested() {
		os.Exit(sshclient.Askpass())
	}
	if len(os.Args) >= 2 && os.Args[1] == "web-proxy-child" {
		os.Exit(webbridge.RunProxyChild(os.Args[2:]))
	}
	if len(os.Args) >= 2 && os.Args[1] == "web-browser-child" {
		if err := webbridge.RunBrowserChild(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "web-connect" {
		if err := tunnel.RunConnect(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "web-ssh" {
		os.Exit(tunnel.RunSSH(os.Args[2:]))
	}
	if len(os.Args) >= 2 && os.Args[1] == vaultKeeperChild {
		if err := runVaultKeeperChild(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "sandbox-worker" {
		sandboxworker.Main()
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == vectors.WorkerCommand {
		if os.Getenv(speechCrashEnv) != "" {
			crashSpeechWorker()
		}
		if err := vectors.Work(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == speech.WorkerCommand {
		if os.Getenv(speechCrashEnv) != "" {
			crashSpeechWorker()
		}
		if err := video.ServeSpeech(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// Servers started by tests, in process or as spawned solomon binaries,
	// listen on loopback only. A wildcard listener from a freshly built
	// executable makes Windows Firewall ask for administrator approval on
	// every run, because each build lives at a new temporary path.
	if _, ok := os.LookupEnv(config.ServerHostEnv); !ok {
		_ = os.Setenv(config.ServerHostEnv, "127.0.0.1")
	}
	dataHome, err := os.MkdirTemp("", "solomon-test-data-")
	if err != nil {
		dataHome = filepath.Join(os.TempDir(), "solomon-test-data-unavailable")
	}
	_ = os.Setenv("XDG_DATA_HOME", dataHome)
	if os.Getenv("SOLOMON_HOME") == "" {
		_ = os.Setenv("SOLOMON_HOME", filepath.Join(dataHome, "solomon"))
	}
	if _, ok := os.LookupEnv(speech.ModelEnv); !ok {
		_ = os.Setenv(speech.ModelEnv, filepath.Join(dataHome, "no-speech-model.bin"))
	}
	logging.LogInit(logging.INFO_LOG_LEVEL)
	ctx, cancel := context.WithCancel(context.Background())
	if wfptest.Available() {
		if err := wfptest.Start(ctx); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	// The Solomon server prepares the sandbox tool directories at startup;
	// do the same so the first sandboxed test does not pay for it.
	isolation.PrepareTools()
	code := m.Run()
	cancel()
	_ = os.RemoveAll(dataHome)
	if acpBuild.dir != "" {
		_ = os.RemoveAll(acpBuild.dir)
	}
	os.Exit(code)
}
