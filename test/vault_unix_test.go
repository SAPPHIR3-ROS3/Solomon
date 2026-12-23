//go:build linux || darwin

package test

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

func TestVaultDirectoryIsHeldAndRefusesReplacements(t *testing.T) {
	uid := uint32(os.Getuid())
	home := t.TempDir()
	path, closeDir, err := vaultsvc.OpenVaultDirForTest(home, uid, uid)
	if err != nil {
		t.Fatal(err)
	}
	defer closeDir()
	vaultDir := filepath.Join(home, "vault")
	if info, err := os.Stat(vaultDir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("vault directory: %v %v", info, err)
	}
	// Moving the directory away does not lead the service elsewhere.
	if err := os.Rename(vaultDir, filepath.Join(home, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "stage"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(path, "stage"), filepath.Join(path, "file")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, "moved", "file")); err != nil {
		t.Fatalf("the file left the open directory: %v", err)
	}

	refused := func(name string, prepare func(home string), owner, service uint32) {
		t.Helper()
		home := t.TempDir()
		prepare(home)
		if _, closeDir, err := vaultsvc.OpenVaultDirForTest(home, owner, service); err == nil {
			_ = closeDir()
			t.Errorf("%s was accepted", name)
		}
	}
	nothing := func(string) {}
	refused("a link", func(home string) { _ = os.Symlink(t.TempDir(), filepath.Join(home, "vault")) }, uid, uid)
	refused("an open directory", func(home string) {
		_ = os.Mkdir(filepath.Join(home, "vault"), 0o755)
		_ = os.Chmod(filepath.Join(home, "vault"), 0o755)
	}, uid, uid)
	refused("a home of another user", nothing, uid+1, uid)
	refused("a directory of the user", func(home string) { _ = os.Mkdir(filepath.Join(home, "vault"), 0o700) }, uid, uid+1)
	if _, _, err := vaultsvc.OpenVaultDirForTest("/etc", 0, uid); err == nil {
		t.Error("a system directory was accepted")
	}
}

// TestVaultFakeDaemon is not a test: the other tests run it as a daemon.
func TestVaultFakeDaemon(t *testing.T) {
	if os.Getenv("SOLOMON_TEST_FAKE_DAEMON") != "" {
		fmt.Println("ready")
		time.Sleep(time.Minute)
	}
}

// startFakeDaemon runs this program as the daemon copy digest of launcher.
func startFakeDaemon(t *testing.T, launcher *vaultsvc.Launcher, digest string) *exec.Cmd {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	stage, err := os.CreateTemp(launcher.Root, ".stage-*")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(stage, source); err != nil {
		t.Fatal(err)
	}
	if err := stage.Close(); err != nil {
		t.Fatal(err)
	}
	image, err := vaultsvc.PlaceForTest(launcher, stage.Name(), digest)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(image, "-test.run=^TestVaultFakeDaemon$")
	command.Env = append(os.Environ(), "SOLOMON_TEST_FAKE_DAEMON=1")
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_ = command.Wait()
	})
	if _, err := io.ReadFull(output, make([]byte, len("ready"))); err != nil {
		t.Fatal(err)
	}
	return command
}

func TestRestartedHelperRecognizesRunningDaemons(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	hardened := startFakeDaemon(t, vaultsvc.NewLauncherForTest(root, false), "aaaa")
	open := startFakeDaemon(t, vaultsvc.NewLauncherForTest(root, true), "cccc")
	known := func(command *exec.Cmd, recordedUnsigned, unsigned bool, digest string, reused bool) bool {
		t.Helper()
		pid := uint32(command.Process.Pid)
		_ = os.Remove(filepath.Join(root, ".daemons.json"))
		if err := vaultsvc.RecordForTest(vaultsvc.NewLauncherForTest(root, recordedUnsigned), pid, digest, reused); err != nil {
			t.Fatal(err)
		}
		_, ok := vaultsvc.NewLauncherForTest(root, unsigned).Caller(pid)
		return ok
	}
	if _, ok := vaultsvc.NewLauncherForTest(root, false).Caller(uint32(hardened.Process.Pid)); ok {
		t.Fatal("a daemon without a record was accepted")
	}
	if known(hardened, false, false, "aaaa", true) {
		t.Fatal("a reused process ID was accepted")
	}
	if known(hardened, false, false, "bbbb", false) {
		t.Fatal("another program was accepted")
	}
	if known(open, true, false, "cccc", false) {
		t.Fatal("a release helper accepted a daemon started without hardening")
	}
	if !known(open, true, true, "cccc", false) {
		t.Fatal("the test helper lost its own daemon")
	}
	// Linux hides a daemon whose image its user cannot read. Here the user owns
	// the image, so this daemon is open and must be refused; root is exempt.
	closed := runtime.GOOS == "darwin" || os.Getuid() == 0
	if known(hardened, false, false, "aaaa", false) != closed {
		t.Fatalf("hardened daemon accepted = %v, want %v", !closed, closed)
	}

	// Once it ends the adopted daemon is forgotten and its copy removed.
	if !known(open, true, true, "cccc", false) {
		t.Fatal("a restarted helper does not recognize a running daemon")
	}
	launcher := vaultsvc.NewLauncherForTest(root, true)
	_ = open.Process.Kill()
	_ = open.Wait()
	if _, ok := launcher.Caller(uint32(open.Process.Pid)); ok {
		t.Fatal("an ended daemon is still accepted")
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(root, "cccc")); os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the copy of an ended daemon was kept")
		}
	}
}

func TestDaemonEnvironmentLoadsNoForeignCode(t *testing.T) {
	env := vaultsvc.UniqueEnvForTest([]string{"A=1", "B=2", "A=3", "broken", "=x", "C=a\x00b"})
	if !slices.Equal(env, []string{"B=2", "A=3"}) {
		t.Fatalf("environment = %q", env)
	}
	// /bin/sh is linked dynamically.
	env = vaultsvc.LoaderSafeForTest("/bin/sh", []string{
		"LD_PRELOAD=/x.so", "LD_AUDIT=/x.so", "GCONV_PATH=/x", "DYLD_INSERT_LIBRARIES=/x.dylib", "PATH=/bin", "LDFLAGS=-s",
	})
	joined := strings.Join(env, " ")
	if !strings.Contains(joined, "PATH=/bin LDFLAGS=-s") {
		t.Fatalf("ordinary variables were lost: %q", env)
	}
	for _, entry := range env {
		if name, _, _ := strings.Cut(entry, "="); name == loaderVariable {
			t.Fatalf("the loader still reads %q", entry)
		}
	}
}

func TestChildrenRunTheReadableDaemonCopy(t *testing.T) {
	dir := t.TempDir()
	hardened := filepath.Join(dir, childproc.HardenedDir, "solomon")
	if got := childproc.Readable(hardened); got != hardened {
		t.Fatalf("without a readable copy: %s", got)
	}
	readable := filepath.Join(dir, "solomon")
	if err := os.WriteFile(readable, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := childproc.Readable(hardened); got != readable {
		t.Fatalf("readable copy: %s", got)
	}
	if got := childproc.Readable("/usr/bin/solomon"); got != "/usr/bin/solomon" {
		t.Fatalf("ordinary program: %s", got)
	}
}
