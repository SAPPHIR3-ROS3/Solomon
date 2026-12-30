package test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/installprogress"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkpolicy"
)

type progressFixture struct {
	*installprogress.View
	out   *bytes.Buffer
	clock time.Time
}

func newProgressFixture(profile termenv.Profile, columns, rows int) *progressFixture {
	fixture := &progressFixture{out: &bytes.Buffer{}, clock: time.Unix(1000, 0)}
	fixture.View = installprogress.NewForTest(fixture.out, installprogress.Options{
		Title: "Solomon hot-install", Version: "v1", Info: "main abc",
		Groups: []installprogress.Group{
			{Name: "Build", Steps: []string{"CLI", "CloakBrowser", "Vault release"}},
			{Name: "Install", Steps: []string{"Helper", "Restart"}},
		},
	}, profile, columns, rows, func() time.Time { return fixture.clock })
	return fixture
}

func (f *progressFixture) feed(lines ...string) {
	_, _ = f.Write([]byte(strings.Join(lines, "\n") + "\n"))
	f.clock = f.clock.Add(1500 * time.Millisecond)
}

func progressScreen(raw string) []string {
	lines, row, overwrite := []string{""}, 0, false
	for len(raw) > 0 {
		switch {
		case strings.HasPrefix(raw, "\x1b[J"):
			if overwrite {
				lines[row] = ""
			}
			lines = lines[:row+1]
			raw = raw[3:]
		case strings.HasPrefix(raw, "\x1b["):
			end := strings.IndexFunc(raw[2:], func(char rune) bool { return char >= '@' && char <= '~' }) + 2
			if raw[end] == 'A' {
				up := 0
				for _, digit := range raw[2:end] {
					up = up*10 + int(digit-'0')
				}
				row -= up
			}
			raw = raw[end+1:]
		case raw[0] == '\r':
			raw, overwrite = raw[1:], true
		case raw[0] == '\n':
			row++
			if row == len(lines) {
				lines = append(lines, "")
			}
			raw, overwrite = raw[1:], true
		default:
			if overwrite {
				lines[row], overwrite = "", false
			}
			lines[row] += raw[:1]
			raw = raw[1:]
		}
	}
	return lines
}

func TestInstallProgressShowsCompletedSkippedAndFinalState(t *testing.T) {
	view := newProgressFixture(termenv.Ascii, 100, 40)
	view.feed("── CLI ──", "    $ CGO_ENABLED=1 go build -ldflags=-s ./cmd/solomon")
	if screen := strings.Join(progressScreen(view.out.String()), "\n"); !strings.Contains(screen, "· Vault release") {
		t.Fatalf("pending steps missing:\n%s", screen)
	}
	view.feed("-- CloakBrowser --", "    CloakBrowser already installed - skipped")
	view.feed("── Vault release ──", "Vault not prepared: offline")
	view.feed("── Helper ──", "    → unchanged - skipped")
	view.feed("── Running chats ──", "Waiting for 2 running chats", "Skip the wait")
	view.feed("── Running chats ──", "Waiting for 1 running chat", "Skip the wait")
	view.feed("── Restart ──", "server started")
	view.Finish("Solomon is running the new build", installprogress.Fact{Name: "Log", Value: "~/x.log"})
	screen := progressScreen(view.out.String())
	text := strings.Join(screen, "\n")
	for _, want := range []string{"  Build", "✓ CLI", "– CloakBrowser", "already installed", "Vault not prepared: offline", "  Install", "– Helper", "unchanged", "waited 3.0s", "✓ Restart", "✓ Solomon is running the new build, 10s", "~/x.log"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"·", "go build", "Skip the wait", "server started"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("leftover %q in:\n%s", unwanted, text)
		}
	}
	if !strings.HasSuffix(view.out.String(), "\x1b[?25h") {
		t.Error("cursor was not restored")
	}
}

func TestInstallProgressFailureKeepsCommandOutput(t *testing.T) {
	view := newProgressFixture(termenv.Ascii, 100, 40)
	view.feed("── CLI ──", "make[1]: Entering directory '/x'", "main.go:4: undefined: broken")
	_, _ = view.Write([]byte("last words without newline"))
	view.Fail(errors.New("prepare installation (running service preserved)").Error())
	text := strings.Join(progressScreen(view.out.String()), "\n")
	for _, want := range []string{"✗ CLI", "failed after 1.5s", "main.go:4: undefined: broken", "last words without newline", "running service preserved"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "Entering directory") || strings.Contains(text, "CloakBrowser") {
		t.Errorf("noise after failure:\n%s", text)
	}
}

func TestInstallProgressLeavesTheTerminalToPasswordPrompts(t *testing.T) {
	view := newProgressFixture(termenv.Ascii, 100, 40)
	view.feed("── Helper ──", "Installing the signed solomonh helper requires administrator authorization.")
	if output := view.out.String(); !strings.HasSuffix(output, "\x1b[?25h") || !strings.Contains(output, "administrator password") {
		t.Fatalf("prompt not isolated: %q", output)
	}
	view.out.WriteString("[sudo] password for user: \n")
	view.feed("Signed solomonh helper installed (v1).", "── Restart ──")
	text := strings.Join(progressScreen(view.out.String()), "\n")
	if !strings.Contains(text, "[sudo] password for user:") || !strings.Contains(text, "✓ Helper") {
		t.Fatalf("prompt overwritten:\n%s", text)
	}
}

func TestInstallProgressDownloadBarAndSizes(t *testing.T) {
	for _, size := range []struct{ columns, rows int }{{100, 40}, {40, 8}, {20, 5}} {
		view := newProgressFixture(termenv.Ascii, size.columns, size.rows)
		view.feed("── Vault release ──")
		view.DownloadProgress(0, 80e6)
		view.clock = view.clock.Add(2 * time.Second)
		view.DownloadProgress(40e6, 80e6)
		view.feed("")
		view.feed("── CLI ──")
		for _, line := range progressScreen(view.out.String()) {
			if ansi.StringWidth(line) >= size.columns {
				t.Errorf("line wider than %d columns: %q", size.columns, line)
			}
		}
	}
	view := newProgressFixture(termenv.Ascii, 100, 40)
	view.feed("── Vault release ──")
	view.DownloadProgress(0, 80e6)
	view.clock = view.clock.Add(2 * time.Second)
	view.DownloadProgress(40e6, 80e6)
	view.DrawForTest()
	text := strings.Join(progressScreen(view.out.String()), "\n")
	for _, want := range []string{"━━━━━━━━━━──────────   50%", "40 / 80 MB", "20 MB/s, 3s left"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestInstallProgressUsesRoyalSapphireWithAzureFallback(t *testing.T) {
	full := newProgressFixture(termenv.TrueColor, 100, 40)
	full.feed("── CLI ──")
	if output := full.out.String(); !strings.Contains(output, "48;2;8;42;84") || !strings.Contains(output, "38;2;59;143;209") {
		t.Errorf("royal sapphire missing: %q", output)
	}
	limited := newProgressFixture(termenv.ANSI256, 100, 40)
	limited.feed("── CLI ──")
	if output := limited.out.String(); !strings.Contains(output, "38;5;117") || strings.Contains(output, "48;") {
		t.Errorf("azure fallback missing: %q", output)
	}
}

func TestQuietBuildToolsReportOnlyFailures(t *testing.T) {
	run := func(directory string) (string, error) {
		command := exec.Command("go", "run", "./scripts/npm_deps", directory, installprogress.QuietFlag)
		command.Dir = repoRoot(t)
		output, err := command.CombinedOutput()
		return string(output), err
	}
	missing := filepath.Join(t.TempDir(), "absent")
	if output, err := run(missing); err == nil || !strings.Contains(output, "package.json is missing") {
		t.Fatalf("failure hidden: %v %q", err, output)
	}
	if _, err := os.Stat(filepath.Join(repoRoot(t), "integrations", "cursor", "node_modules")); err != nil {
		t.Skip("Cursor dependencies are not installed")
	}
	if output, err := run("integrations/cursor"); err != nil || strings.TrimSpace(output) != "" {
		t.Fatalf("successful quiet run printed: %v %q", err, output)
	}
}

func TestInstallProgressListsEveryReachableAddress(t *testing.T) {
	view := newProgressFixture(termenv.Ascii, 100, 40)
	view.Finish("Done", append(installprogress.AddressFacts(daemon.State{
		LocalURL: "http://localhost:64000",
		Addresses: []daemon.ReachableAddress{
			{Kind: "tailscale", Interface: "tailscale0", URL: "http://100.64.0.2:64000"},
			{Kind: "tailscale", Interface: "tailscale0", URL: "http://node.team.ts.net:64000"},
			{Kind: "local", Interface: "eth0", URL: "http://192.168.1.10:64000"},
			{Kind: "local", Interface: "wg0", URL: "http://10.8.0.1:64000"},
			{Kind: "local", Interface: "wlan0", URL: "http://192.168.1.11:64000"},
		},
	}, networkpolicy.Policy{Disabled: map[string]bool{"wlan0": true}}), installprogress.Fact{Name: "Log", Value: "~/x.log"})...)
	text := strings.Join(progressScreen(view.out.String()), "\n")
	want := strings.Join([]string{
		"  Local      http://localhost:64000",
		"  Network    http://192.168.1.10:64000      eth0",
		"             http://10.8.0.1:64000          wg0",
		"  Tailscale  http://100.64.0.2:64000        tailscale0",
		"             http://node.team.ts.net:64000  MagicDNS",
		"  Log        ~/x.log",
	}, "\n")
	if !strings.Contains(text, want) || strings.Contains(text, "192.168.1.11") {
		t.Fatalf("addresses:\n%s\nwant:\n%s", text, want)
	}
}
