package test

import (
	"context"
	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/broker"
	"os"
	"path/filepath"
	"testing"
)

func TestGoFormatRecovery(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "sample.go")
	before := "package sample\nfunc f( ){ }\n"
	if err := os.WriteFile(path, []byte(before), 0600); err != nil {
		t.Fatal(err)
	}
	original := agenttools.LanguageServers
	t.Cleanup(func() { agenttools.LanguageServers = original })
	calls := 0
	agenttools.LanguageServers = func(_ context.Context, req broker.Request) (broker.Response, error) {
		calls++
		return broker.Response{ErrorCode: broker.ServerUnavailable, Error: "server unavailable"}, nil
	}
	env := &agenttools.Env{ProjRoot: root, ChatID: "format-recovery-test"}
	args := map[string]any{"action": "format", "path": "missing.go"}
	if _, err := queryLanguage(env, args); err == nil || calls != 0 {
		t.Fatalf("preflight: calls=%d err=%v", calls, err)
	}
	args["path"] = "sample.go"
	preview := mustQueryLanguage(t, env, args)
	if preview.Applied || fixtureText(t, root, "sample.go") != before || calls != 1 {
		t.Fatalf("unexpected preview: %+v calls=%d", preview, calls)
	}
	args["apply"] = true
	applied := mustQueryLanguage(t, env, args)
	if !applied.Applied || fixtureText(t, root, "sample.go") != "package sample\n\nfunc f() {}\n" || calls != 1 {
		t.Fatalf("unexpected recovery: %+v calls=%d", applied, calls)
	}
	other := &agenttools.Env{ProjRoot: root, ChatID: "format-recovery-other"}
	mustQueryLanguage(t, other, args)
	if calls != 2 {
		t.Fatalf("memory leaked across chats: calls=%d", calls)
	}
	args["line"] = 1
	if _, err := queryLanguage(env, args); err == nil || calls != 3 {
		t.Fatalf("range requests must not use whole-file fallback: calls=%d err=%v", calls, err)
	}
}
