package test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNightlyCLISavesTheChannelWhenTheCheckFails(t *testing.T) {
	binary, home := acpBinary(t), cliHome(t)
	if err := os.MkdirAll(filepath.Join(home, "run"), 0o700); err != nil {
		t.Fatal(err)
	}
	limited := fmt.Sprint(time.Now().Add(time.Hour).Unix())
	if err := os.WriteFile(filepath.Join(home, "run", "github-rate-limit"), []byte(limited), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		command := exec.Command(binary, append([]string{"nightly"}, args...)...)
		output, _ := command.CombinedOutput()
		return string(output)
	}
	if output := run("on"); strings.Contains(output, "panic") || !strings.Contains(output, "rate limit reached") {
		t.Fatal(output)
	}
	if output := run(); strings.TrimSpace(output) != "Update channel: nightly" {
		t.Fatal(output)
	}
	if output := run("off"); !strings.Contains(output, "Update channel: stable") {
		t.Fatal(output)
	}
	if output := run("maybe"); !strings.Contains(output, "usage: solomon nightly") {
		t.Fatal(output)
	}
}
