package test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/replcomplete"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/turnloop"
	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func TestSubagentSetupFailureClearsRunningStatus(t *testing.T) {
	for _, background := range []bool{false, true} {
		name := "synchronous"
		if background {
			name = "background"
		}
		t.Run(name, func(t *testing.T) {
			setSolomonHome(t, t.TempDir())
			cfg := &config.Root{Current: config.Current{Provider: "test", Model: "test-model"}}
			r := agentruntime.NewTestRuntime(cfg, nil, "setup-failure", t.TempDir(), &chatstore.Session{ID: "parent"}, io.Discard)
			_, err := r.RunSubagentToolForTest(context.Background(), agentruntime.NestedRunConfig{
				Task: "inspect", SysPromptPath: filepath.Join(t.TempDir(), "missing.tmpl"),
				RunInBackground: background, Origin: chatstore.SubOriginParent,
				ProjectHex: "setup-failure", ToolCall: chatstore.ToolCall{ID: "setup-call", Name: "subagent"},
			})
			if !background && err == nil {
				t.Fatal("expected setup failure")
			}
			if background && err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(2 * time.Second)
			for {
				sessions, readErr := chatstore.ListSubSessions("setup-failure")
				if readErr != nil {
					t.Fatal(readErr)
				}
				active, readErr := chatstore.ReadActiveSubagents()
				if readErr != nil {
					t.Fatal(readErr)
				}
				if len(sessions) == 1 && sessions[0].Status == chatstore.SubStatusPaused && len(active.Agents) == 0 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("setup failure left stale activity: sessions=%+v active=%+v", sessions, active)
				}
				time.Sleep(10 * time.Millisecond)
			}
		})
	}
}

func TestSubagentFailurePreservesSubchatMetadata(t *testing.T) {
	env := &agenttools.Env{
		CurrentMode: func() string { return "agent" },
		SetMode:     func(string) {},
		RunSubagent: func(context.Context, agenttools.SubagentRequest) (agenttools.SubagentResponse, error) {
			return agenttools.SubagentResponse{SubchatID: "child", Status: "paused", Output: "Partial progress"}, fmt.Errorf("provider failed")
		},
	}
	result, err := agenttools.Exec(context.Background(), env, "agent", tooling.Invocation{
		Name: "subagent",
		Args: json.RawMessage("{\"task\":\"Verify the failure\",\"intent\":\"Test subagent failure metadata\"}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["ok"] != false || payload["subchatId"] != "child" || payload["status"] != "paused" || payload["output"] != "Partial progress" || payload["error"] != "provider failed" {
		t.Fatalf("lost failed subchat metadata: %s", encoded)
	}
}

func TestSubagentReasoningCommand(t *testing.T) {
	cfg := &config.Root{ReasoningEffort: "low"}
	var out bytes.Buffer
	var saved []string
	deps := commands.Deps{Cfg: cfg, Out: &out, SaveCfg: func() error {
		saved = append(saved, cfg.SubagentReasoningEffort)
		return nil
	}}
	for _, tc := range []struct {
		input, output string
	}{
		{"reasoning subagent high", "subagent_reasoning_effort=high"},
		{"reasoning subagent", "subagent_reasoning_effort=high"},
		{"reasoning sub med", "subagent_reasoning_effort=medium"},
		{"reasoning subagent reset", "subagent_reasoning_effort=none"},
	} {
		out.Reset()
		if err := commands.Reasoning(deps, strings.Fields(tc.input)); err != nil {
			t.Fatalf("%s: %v", tc.input, err)
		}
		if !strings.Contains(out.String(), tc.output) {
			t.Errorf("%s: got %q, want %q", tc.input, out.String(), tc.output)
		}
	}
	if cfg.ReasoningEffort != "low" || len(saved) != 3 || strings.Join(saved, ",") != "high,medium," {
		t.Fatalf("main effort = %q, saved subagent efforts = %q", cfg.ReasoningEffort, saved)
	}
}

func TestSubagentReasoningCompletion(t *testing.T) {
	env := replcomplete.ReplCompleteEnv{}
	for _, tc := range []struct{ input, suffix string }{
		{"/reasoning su", "bagent"},
		{"/reasoning subagent hi", "gh"},
		{"/reasoning subagent re", "set"},
		{"/reasoning sub re", "set"},
	} {
		line := []rune(tc.input)
		if got, _ := replcomplete.ReplCompleteDo(env, line, len(line)); len(got) != 1 || string(got[0]) != tc.suffix {
			t.Errorf("completion for %q = %q, want %q", tc.input, got, tc.suffix)
		}
		if got := replcomplete.SlashSuggest(env, tc.input, nil); got != tc.input+tc.suffix {
			t.Errorf("suggestion for %q = %q, want %q", tc.input, got, tc.input+tc.suffix)
		}
	}
}

func TestSubagentDoneSystemMessageFormat(t *testing.T) {
	msg := agentruntime.SubagentDoneSystemMessageForTest("rispondi-ok", "abc123")
	plain := termcolor.Plain(termcolor.FormatSystemBlock(msg))
	if !strings.Contains(plain, "subagent rispondi-ok done") {
		t.Fatalf("missing title line: %q", plain)
	}
	if !strings.Contains(plain, "\tabc123") {
		t.Fatalf("missing indented hash: %q", plain)
	}
	if strings.Contains(plain, "resume=") {
		t.Fatalf("old resume format: %q", plain)
	}
}

func TestWriteSystemDeferredDuringStreaming(t *testing.T) {
	var buf bytes.Buffer
	turnloop.EnterStreaming()
	turnloop.WriteSystemDeferred(&buf, "subagent x done\n\thash")
	if buf.Len() != 0 {
		t.Fatalf("should queue while streaming, got %q", buf.String())
	}
	turnloop.LeaveStreaming(&buf)
	if !strings.Contains(termcolor.Plain(buf.String()), "subagent x done") {
		t.Fatalf("expected flush after stream end: %q", buf.String())
	}
}
