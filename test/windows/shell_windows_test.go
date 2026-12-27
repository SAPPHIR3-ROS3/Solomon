package windows_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"golang.org/x/sys/windows"
)

func TestWindowsSandboxGitOnPath(t *testing.T) {
	var installed bool
	for _, key := range []string{"ProgramW6432", "ProgramFiles", "ProgramFiles(x86)"} {
		if root := os.Getenv(key); root != "" {
			if _, err := os.Stat(filepath.Join(root, "Git", "cmd", "git.exe")); err == nil {
				installed = true
				break
			}
		}
	}
	if !installed {
		t.Skip("requires Git for Windows installed under Program Files")
	}
	root := t.TempDir()
	t.Setenv("SOLOMON_HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"})
	cmd := tools.NewShellCommand(ctx, root, "git --version")
	close, err := isolation.Prepare(ctx, cmd, false)
	if err != nil {
		t.Fatal(err)
	}
	defer close()
	out, err := isolation.CombinedOutput(cmd)
	if err != nil || !strings.Contains(string(out), "git version ") {
		t.Fatalf("Git from sandbox PATH: %v: %s", err, out)
	}
}

// An entry left on the desktop of the user stops the sandbox of Chrome.
func TestWindowsSandboxLeavesUserDesktopAlone(t *testing.T) {
	user32 := windows.NewLazySystemDLL("user32.dll")
	station, _, _ := user32.NewProc("GetProcessWindowStation").Call()
	desktop, _, _ := user32.NewProc("GetThreadDesktop").Call(uintptr(windows.GetCurrentThreadId()))
	permissions := func() string {
		t.Helper()
		var all string
		for _, handle := range []uintptr{station, desktop} {
			descriptor, err := windows.GetSecurityInfo(windows.Handle(handle), windows.SE_WINDOW_OBJECT, windows.DACL_SECURITY_INFORMATION)
			if err != nil {
				t.Skipf("requires a readable desktop: %v", err)
			}
			all += descriptor.String() + "\n"
		}
		return all
	}
	before := permissions()
	if strings.Count(before, ";;;AC)") < 2 {
		t.Skip("requires the desktop of a signed-in user")
	}
	root := t.TempDir()
	t.Setenv("SOLOMON_HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"})
	shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-Command", "'desktop-ready'")
	cmd.Dir = root
	close, err := isolation.Prepare(ctx, cmd, false)
	if err != nil {
		t.Fatal(err)
	}
	defer close()
	if during := permissions(); during != before {
		t.Fatalf("the sandbox changed the desktop:\n%s\nbefore:\n%s", during, before)
	}
	if out, err := isolation.CombinedOutput(cmd); err != nil || !strings.Contains(string(out), "desktop-ready") {
		t.Fatalf("PowerShell without its own desktop entry: %v: %s", err, out)
	}
}

func TestWindowsPowerShell(t *testing.T) {
	shells := []string{filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")}
	if root := os.Getenv("ProgramW6432"); root != "" {
		pwsh := filepath.Join(root, "PowerShell", "7", "pwsh.exe")
		if info, err := os.Stat(pwsh); err == nil && info.Mode().IsRegular() {
			shells = append(shells, pwsh)
		}
	} else if pwsh, err := exec.LookPath("pwsh.exe"); err == nil {
		shells = append(shells, pwsh)
	}
	for _, shell := range shells {
		t.Run(filepath.Base(shell), func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "workspace with ' quote")
			if err := os.Mkdir(root, 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("SOLOMON_HOME", t.TempDir())
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"})
			cmd := exec.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-Command", `Set-Content -LiteralPath 'result.txt' -Value 'powershell-ready'; Get-Content -LiteralPath 'result.txt'`)
			cmd.Dir = root
			close, err := isolation.Prepare(ctx, cmd, false)
			if err != nil {
				t.Fatal(err)
			}
			defer close()
			if len(shells) > 1 && filepath.IsAbs(shells[1]) &&
				strings.EqualFold(filepath.Base(shells[1]), "pwsh.exe") &&
				strings.EqualFold(filepath.Dir(shells[1]), filepath.Join(os.Getenv("ProgramFiles"), "PowerShell", "7")) &&
				!strings.EqualFold(filepath.Base(cmd.Path), "pwsh.exe") {
				t.Fatalf("expected installed PowerShell 7, got %q", cmd.Path)
			}
			t.Logf("sandbox path=%q dir=%q args=%q env=%q", root, cmd.Dir, cmd.Args, cmd.Env)
			out, err := isolation.CombinedOutput(cmd)
			if err != nil || !strings.Contains(string(out), "powershell-ready") {
				t.Fatalf("PowerShell sandbox: %v\npath=%q\ndir=%q\nargs=%q\nenv=%q\noutput=%q", err, root, cmd.Dir, cmd.Args, cmd.Env, out)
			}
			data, err := os.ReadFile(filepath.Join(root, "result.txt"))
			if err != nil || !strings.Contains(string(data), "powershell-ready") {
				t.Fatalf("PowerShell working directory: %v %s", err, data)
			}
		})
	}
}
