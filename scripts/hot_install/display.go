package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/installprogress"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkpolicy"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sourcebuild"
)

const (
	stepHelper      = "Agent Permissions helper"
	stepRunning     = "Running chats"
	stepStop        = "Stop server and clients"
	stepBinaries    = "CLI, desktop and standalone"
	stepRestart     = "Restart and verify"
	stepCursorDeps  = "Cursor dependencies"
	stepVault       = "Vault release"
	unchangedNotice = "    → unchanged - skipped"
)

var installPlan = []installprogress.Group{
	{Name: "Build", Steps: []string{
		"Claude Sub dependencies", "Cursor proxy and bundle", "GUI and desktop", "CLI", "Standalone",
		"CloakBrowser", stepCursorDeps, stepVault,
	}},
	{Name: "Install", Steps: []string{
		stepHelper, stepStop, stepBinaries, "Prompt templates", "Cursor integration", stepRestart,
	}},
}

type display struct {
	view    *installprogress.View
	log     io.Writer
	logPath string
}

type countingWriter struct {
	io.Writer
	written int
}

func (w *countingWriter) Write(data []byte) (int, error) {
	n, err := w.Writer.Write(data)
	w.written += n
	return n, err
}

func newDisplay(status sourcebuild.Status, log io.Writer) *display {
	d := &display{log: log, logPath: status.Log}
	if !installprogress.Supported(os.Stdout) {
		fmt.Printf("\n=== Solomon hot-install (%s) ===\nRebuild %s · log: %s\n", buildVersion(), status.ID, status.Log)
		return d
	}
	d.view = installprogress.Start(os.Stdout, installprogress.Options{
		Title: "Solomon hot-install", Version: buildVersion(), Info: status.Revision(),
		Groups: installPlan, Started: status.StartedAt,
	})
	return d
}

func (d *display) screen() io.Writer {
	if d.view != nil {
		return d.view
	}
	return os.Stdout
}

func (d *display) Write(data []byte) (int, error) {
	_, _ = d.screen().Write(data)
	return d.log.Write(data)
}

func (d *display) DownloadProgress(done, total int64) {
	if d.view != nil {
		d.view.DownloadProgress(done, total)
	}
}

func (d *display) note(text string) {
	if d.view != nil {
		d.view.Note(text)
		return
	}
	fmt.Println("\n" + text)
}

func (d *display) detach(message string) {
	if d.view != nil {
		d.view.Detach(message, installprogress.Fact{Name: "Log", Value: shortPath(d.logPath)})
		return
	}
	fmt.Printf("\n%s (%s).\n", message, d.logPath)
}

func (d *display) finish() {
	if d.view == nil {
		fmt.Println("\n=== hot-install done ===")
		return
	}
	var facts []installprogress.Fact
	if state, err := serverruntime.LoadState(); err == nil {
		policy, _ := networkpolicy.Read()
		facts = installprogress.AddressFacts(state, policy)
	}
	d.view.Finish("Solomon is running the new build", append(facts, installprogress.Fact{Name: "Log", Value: shortPath(d.logPath)})...)
}

func (d *display) fail(err error) {
	if d.view != nil {
		d.view.Fail(err.Error(), installprogress.Fact{Name: "Log", Value: shortPath(d.logPath)})
		return
	}
	fmt.Fprintln(os.Stderr, "hot-install failed:", err)
}

func step(out io.Writer, name string) {
	fmt.Fprintf(out, "\n%s\n", installprogress.Marker(name))
}

func reportWaiting(out io.Writer, active int) {
	step(out, stepRunning)
	noun := "chats"
	if active == 1 {
		noun = "chat"
	}
	fmt.Fprintf(out, "Waiting for %d running %s\nSkip the wait with: make hot-install NOW=1\n", active, noun)
	sourcebuild.ReportPhase(sourcebuild.PhaseWaiting, fmt.Sprintf("Waiting for %d running chat(s) to finish", active))
}

func buildVersion() string {
	if version := os.Getenv("VERSION"); version != "" {
		return version
	}
	return "dev"
}

func shortPath(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if rest, ok := strings.CutPrefix(path, home+string(os.PathSeparator)); ok {
		return "~" + string(os.PathSeparator) + rest
	}
	return path
}
