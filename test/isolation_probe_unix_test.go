//go:build !windows

package test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"solomon/internal/isolation"
)

func TestContainerProbeIgnoresProcessesLeftByTheEngine(t *testing.T) {
	dir := t.TempDir()
	release := filepath.Join(dir, "release")
	if err := syscall.Mkfifo(release, 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\n(read -r _ <\"" + release + "\") &\n"
	for _, name := range []string{"docker", "podman"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Cleanup(func() {
		if file, err := os.OpenFile(release, os.O_RDWR, 0); err == nil {
			_, _ = file.WriteString("\n\n")
			_ = file.Close()
		}
	})
	done := make(chan []isolation.Backend, 1)
	go func() { done <- isolation.Available(t.Context()) }()
	select {
	case backends := <-done:
		for _, backend := range backends[1:] {
			if !backend.Available {
				t.Errorf("%s is unavailable: %s", backend.Name, backend.Reason)
			}
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the probe waits for a process the engine left running")
	}
}
