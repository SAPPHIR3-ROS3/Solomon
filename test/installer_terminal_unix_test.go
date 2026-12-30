//go:build !windows

package test

import (
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
)

const terminalInstallerFixture = `
source "$1"; mode="$2"
uname() { echo Linux; }
rc_file() { echo "$HOME/.zshrc"; }
ensure_go() { UI_SKIPPED='already installed'; }
ensure_make() {
  curl() { printf 'HTTP/2 200\r\nContent-Length: 4000000\r\n\r\n' >"$3"; printf '%02000000d' 0 >"$6"; sleep 0.5; }
  installer_fetch https://example.invalid/make "$HOME/make"
}
install_cloakbrowser() {
  echo 'npm noise'
  if [[ "$mode" == failure ]]; then echo 'registry unreachable' >&2; false; fi
}
setup_shell() { UI_NOTE='~/.zshrc'; }
configure_runtime_defaults() { UI_NOTE='port 64000'; }
ensure_linux_desktop_libraries() {
  ui_pause 'administrator password'
  read -r -p 'fixture password: ' answer </dev/tty 2>&8
  ui_resume
  [[ "$answer" == secret ]]
}
install_solomon() ( ui_warn 'helper unchanged'; )
main
`

func runTerminalInstaller(t *testing.T, mode string, environment ...string) (string, error) {
	t.Helper()
	command := exec.Command(installerBash(t), "-c", terminalInstallerFixture, "installer", installerScriptFixture(t), mode)
	home := t.TempDir()
	command.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "TMPDIR=" + home, "LANG=C.UTF-8", "TERM=xterm-256color"}, environment...)
	terminal, err := pty.StartWithSize(command, &pty.Winsize{Rows: 40, Cols: 100})
	if err != nil {
		t.Fatal(err)
	}
	defer terminal.Close()
	timeout := time.AfterFunc(30*time.Second, func() { _ = command.Process.Kill() })
	defer timeout.Stop()
	var output strings.Builder
	buffer, answered := make([]byte, 4096), false
	for {
		n, readErr := terminal.Read(buffer)
		output.Write(buffer[:n])
		if !answered && strings.Contains(output.String(), "fixture password: ") {
			answered = true
			_, _ = io.WriteString(terminal, "secret\n")
		}
		if readErr != nil {
			break
		}
	}
	err = command.Wait()
	leftovers, _ := os.ReadDir(home)
	for _, entry := range leftovers {
		if mode == "success" && strings.HasPrefix(entry.Name(), "solomon-install.") {
			t.Errorf("installer left %s behind", entry.Name())
		}
	}
	return output.String(), err
}

func TestUnixInstallerTerminalChecklist(t *testing.T) {
	output, err := runTerminalInstaller(t, "success", "COLORTERM=truecolor")
	if err != nil {
		t.Fatalf("terminal installation: %v\n%s", err, output)
	}
	if !strings.Contains(output, "48;2;8;42;84") || !strings.Contains(output, "38;2;59;143;209") {
		t.Errorf("royal sapphire missing: %q", output)
	}
	if !strings.Contains(output, " 50%") || !strings.Contains(output, "2.0 / 4.0 MB") {
		t.Errorf("download progress missing: %q", output)
	}
	screen := strings.Join(progressScreen(output), "\n")
	for _, want := range []string{"– Go", "already installed", "✓ GNU Make", "✓ CloakBrowser", "~/.zshrc", "port 64000", "! System libraries", "✓ System libraries", "helper unchanged", "✓ Solomon is installed", "source ~/.zshrc"} {
		if !strings.Contains(screen, want) {
			t.Errorf("missing %q in:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, "npm noise") || strings.Contains(screen, "·") {
		t.Errorf("leftover output:\n%s", screen)
	}
}

func TestUnixInstallerTerminalFailureShowsCause(t *testing.T) {
	output, err := runTerminalInstaller(t, "failure")
	if err == nil {
		t.Fatal("failure was ignored")
	}
	if !strings.Contains(output, "38;5;117") || strings.Contains(output, "48;2;") {
		t.Errorf("azure fallback missing: %q", output)
	}
	screen := strings.Join(progressScreen(output), "\n")
	for _, want := range []string{"✗ CloakBrowser", "registry unreachable", "Exit code  1", "Next", "Log"} {
		if !strings.Contains(screen, want) {
			t.Errorf("missing %q in:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, "✓ Shell PATH") || strings.Contains(screen, "is installed") {
		t.Errorf("continued after failure:\n%s", screen)
	}
	if !strings.Contains(output, "\x1b[?25h") {
		t.Error("cursor was not restored")
	}
}
