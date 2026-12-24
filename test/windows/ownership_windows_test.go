package windows_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func setOwner(t *testing.T, sid *windows.SID, paths ...string) {
	t.Helper()
	for _, path := range paths {
		if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION, sid, nil, nil, nil); err != nil {
			t.Skipf("requires an elevated administrator session: %v", err)
		}
	}
}

func TestWindowsAcceptsAdministratorRepositories(t *testing.T) {
	if _, err := exec.LookPath("git.exe"); err != nil {
		t.Skip("requires Git")
	}
	useTestHome(t)
	t.Setenv("SOLOMON_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	repository := filepath.Join(root, "repo")
	nested := filepath.Join(repository, "vendor", "nested")
	for _, path := range []string{repository, nested} {
		if out, err := exec.Command("git", "init", "-q", path).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	administrators, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		t.Fatal(err)
	}
	setOwner(t, administrators, repository, filepath.Join(repository, ".git"), nested, filepath.Join(nested, ".git"))
	const command = "git status --short && echo accepted || echo refused"
	for _, files := range []string{"workspace", "user"} {
		for _, run := range []struct{ root, command string }{
			{repository, command}, {root, "cd repo && " + command}, {repository, `cd vendor\nested && ` + command},
		} {
			if out := environmentShell(t, run.root, files, run.command); !strings.HasSuffix(out, "accepted") {
				t.Errorf("%s: %s: %s", files, run.command, out)
			}
		}
	}

	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(root, "foreign")
	if err := os.Mkdir(foreign, 0700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", foreign).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	setOwner(t, system, filepath.Join(foreign, ".git"), foreign)
	if out := environmentShell(t, root, "workspace", "cd foreign && "+command); !strings.Contains(out, "dubious ownership") {
		t.Errorf("repository of another account was accepted: %s", out)
	}
}

func TestWindowsSandboxFilesBelongToUser(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	root := t.TempDir()
	environmentShell(t, root, "workspace", "mkdir created && echo x > created\\file.txt")
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"created", `created\file.txt`} {
		descriptor, err := windows.GetNamedSecurityInfo(filepath.Join(root, name), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		if owner, _, err := descriptor.Owner(); err != nil || !owner.Equals(user.User.Sid) {
			t.Errorf("%s belongs to %v, want %v: %v", name, owner, user.User.Sid, err)
		}
	}
}
