package test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
)

func startRun(t *testing.T, registry *runs.Registry, owner filelocks.Agent, kind runs.Kind) *runs.Run {
	t.Helper()
	ctx, cancel := context.WithCancelCause(t.Context())
	run, err := registry.Start(runs.Spec{Kind: kind, ProjectID: testProjectHex, ChatID: "runs", Intent: "work", Command: "serve", Owner: owner, Background: true}, cancel)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		<-ctx.Done()
		run.Finish(runs.Outcome{Status: runs.StatusStopped, Reason: context.Cause(ctx).Error()})
	}()
	return run
}

func TestRunLogKeepsTheNewestOutput(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	run := startRun(t, &runs.Registry{}, filelocks.Agent{ID: "main"}, runs.Shell)
	line := strings.Repeat("x", 1023) + "\n"
	for range runs.MaxLogBytes/1024 + 2048 {
		if _, err := run.Log.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = run.Log.Write([]byte("Needle here\nthe end\n"))
	lines, err := run.Log.Tail("main", 2, false, "")
	if err != nil || lines.Text != "Needle here\nthe end" || !lines.Dropped || int64(lines.Matched)*1024 > runs.MaxLogBytes+2048 {
		t.Fatalf("lines=%d matched=%d dropped=%v err=%v", lines.Shown, lines.Matched, lines.Dropped, err)
	}
	if lines, err = run.Log.Tail("main", 10, false, "needle"); err != nil || lines.Text != "Needle here" {
		t.Fatalf("filtered=%q err=%v", lines.Text, err)
	}
	_, _ = run.Log.Write([]byte("fresh\n"))
	if lines, err = run.Log.Tail("main", 10, true, ""); err != nil || lines.Text != "fresh" {
		t.Fatalf("new=%q err=%v", lines.Text, err)
	}
	run.Stop(runs.ErrStoppedByAgent)
	<-run.Done()
}

func TestRunsBelongToTheirAgents(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	registry := &runs.Registry{}
	main := filelocks.Agent{ID: "main", Name: "main"}
	child := filelocks.Agent{ID: "child", Name: "child", Ancestors: []string{"main"}}
	sibling := filelocks.Agent{ID: "sibling", Name: "sibling", Ancestors: []string{"main"}}
	own, server := startRun(t, registry, child, runs.Orchestrate), startRun(t, registry, child, runs.Shell)
	for agent, want := range map[string]int{"main": 2, "child": 2, "sibling": 0} {
		viewer := map[string]filelocks.Agent{"main": main, "child": child, "sibling": sibling}[agent]
		if got := registry.List(testProjectHex, "runs", viewer); len(got) != want {
			t.Fatalf("%s sees %d runs, want %d", agent, len(got), want)
		}
	}
	if err := registry.StopOwned(t.Context(), child, runs.Orchestrate); err != nil {
		t.Fatal(err)
	}
	if own.Outcome().Status != runs.StatusStopped || server.Outcome().Status != runs.StatusRunning {
		t.Fatalf("script=%v server=%v", own.Outcome(), server.Outcome())
	}
	registry.Adopt(child, main)
	if got := registry.List(testProjectHex, "runs", child); len(got) != 0 {
		t.Fatalf("the ended subagent still owns %d runs", len(got))
	}
	registry.RenameChat(testProjectHex, "runs", "renamed")
	if got := registry.List(testProjectHex, "renamed", main); len(got) != 2 {
		t.Fatalf("the renamed chat has %d runs", len(got))
	}
	if err := registry.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if server.Outcome().Reason != runs.ErrShutdown.Error() {
		t.Fatalf("server=%v", server.Outcome())
	}
	if ended := registry.TakeEndedShells(testProjectHex, "renamed", main); len(ended) != 1 || ended[0].RunID != server.ID {
		t.Fatalf("ended=%v", ended)
	}
	if ended := registry.TakeEndedShells(testProjectHex, "renamed", main); len(ended) != 0 {
		t.Fatalf("told twice: %v", ended)
	}
}

func TestRenewingLocksExtendsThem(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	root := canonicalTempDir(t)
	agent := filelocks.Agent{ID: "run", Name: "run"}
	if err := filelocks.Acquire(t.Context(), agent, []string{filepath.Join(root, "a.txt")}, "work", 0); err != nil {
		t.Fatal(err)
	}
	expiry := func() time.Time {
		locks, err := filelocks.List(root)
		if err != nil || len(locks) != 1 {
			t.Fatalf("locks=%v err=%v", locks, err)
		}
		return locks[0].Expires
	}
	before := expiry()
	time.Sleep(20 * time.Millisecond)
	if err := filelocks.Renew(agent); err != nil {
		t.Fatal(err)
	}
	if !expiry().After(before) {
		t.Fatal("the lock was not extended")
	}
}
