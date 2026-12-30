package test

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUsageApprovalPresentation(t *testing.T) {
	name := "mission"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(t.TempDir(), name)
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build terminal: %v\n%s", err, out)
	}
	for _, width := range []string{"60", "120"} {
		out, err := exec.Command(binary, "--snapshot", width, "40", "usage-approval").CombinedOutput()
		if err != nil {
			t.Fatal(err)
		}
		for _, expected := range []string{"Usage approval", "orchestrate", "shell", "Host execution", "verify host approval", "printf approved-command  ", "printf second-line", "Allow once", "Deny"} {
			if !strings.Contains(string(out), expected) || strings.Contains(string(out), "trueshell") {
				t.Fatalf("%s-wide approval lacks %s: %s", width, expected, out)
			}
		}
	}
}
