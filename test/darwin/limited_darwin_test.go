package darwin_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestDarwinRestrictedUser(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("suite already runs without root privileges")
	}
	home, err := os.MkdirTemp("/tmp", "solomon-user-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	if err := os.Chown(home, 501, 20); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pattern := "^(TestDarwinChild|TestDarwinNative|TestDarwinProcessBoundary|TestDarwinWebChild|TestDarwinWebGateway)$"
	cmd := exec.CommandContext(ctx, executable, "-test.run="+pattern, "-test.v", "-test.count=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 501, Gid: 20}}
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "HOME=") && !strings.HasPrefix(entry, "TMPDIR=") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Env = append(cmd.Env, "HOME="+home, "TMPDIR=/tmp")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "PASS") {
		t.Fatalf("non-root Darwin suite: %v\n%s", err, out)
	}
	t.Logf("non-root Darwin suite:\n%s", out)
}
