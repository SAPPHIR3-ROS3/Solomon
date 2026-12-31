package test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filedigest"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
)

const digestSource = `package shop

type Cart struct {
	Items []Item
}

func (c *Cart) Total() int {
	total := 0
	for _, item := range c.Items {
		total += item.Price
	}
	return total
}

func (c *Cart) Clear() {
	c.Items = nil
}
`

func digestReader(files map[string]string) filedigest.ReadFile {
	return func(path string) (string, string, error) {
		content, ok := files[strings.TrimPrefix(path, "/p/")]
		if !ok {
			return "", "", errors.New("missing")
		}
		return "/p/" + strings.TrimPrefix(path, "/p/"), content, nil
	}
}

func TestFileDigestCopiesRealLines(t *testing.T) {
	read := digestReader(map[string]string{"cart.go": digestSource})
	total := "7  func (c *Cart) Total() int {\n8  \ttotal := 0\n9  \tfor _, item := range c.Items {\n10  \t\ttotal += item.Price\n11  \t}\n12  \treturn total\n13  }"
	for name, tc := range map[string]struct {
		block, want string
	}{
		"whole function":  {"path: cart.go\nfrom: func (c *Cart) Total() int {\nto: }", total},
		"numbered quote":  {"path: cart.go\nfrom: 7  func (c *Cart) Total() int {\nto: 13  }", total},
		"windows lines":   {"path: cart.go\r\nfrom: func (c *Cart) Total() int {\r\nto: }\r\n", total},
		"lost indents":    {"path: cart.go\nfrom: total := 0\nto: total += item.Price", "8  \ttotal := 0\n9  \tfor _, item := range c.Items {\n10  \t\ttotal += item.Price"},
		"one line":        {"path: cart.go\nfrom: \tc.Items = nil", "16  \tc.Items = nil"},
		"overlap":         {"path: cart.go\nfrom: \ttotal := 0\nto: \treturn total\npath: /p/cart.go\nfrom: func (c *Cart) Total() int {\nto: }", total},
		"separate pieces": {"path: cart.go\nfrom: \tc.Items = nil\nfrom: package shop", "1  package shop\n…\n16  \tc.Items = nil"},
	} {
		t.Run(name, func(t *testing.T) {
			got := filedigest.Render(tc.block, 0, read)
			if !strings.HasSuffix(got, "### /p/cart.go (17 lines)\n```\n"+tc.want+"\n```") {
				t.Fatalf("digest:\n%s", got)
			}
		})
	}
}

func TestFileDigestNeverInventsLines(t *testing.T) {
	read := digestReader(map[string]string{"cart.go": digestSource})
	for name, block := range map[string]string{
		"unknown line":   "path: cart.go\nfrom: func (c *Cart) Add() {\nto: }",
		"ambiguous line": "path: cart.go\nfrom: }\nto: }",
		"missing file":   "path: gone.go\nfrom: package gone",
		"no path":        "from: package shop",
		"empty":          "",
	} {
		if got := filedigest.Render(block, 0, read); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
	got := filedigest.Render("path: cart.go\nfacts: Total sums prices\n- no discounts\nfrom: invented\npath: gone.go\nfacts: was a stub", 0, read)
	if !strings.HasSuffix(got, "### /p/cart.go (17 lines)\nTotal sums prices\n- no discounts\n\n### gone.go (not readable now)\nwas a stub") {
		t.Fatalf("facts:\n%s", got)
	}
}

func TestFileDigestStaysInsideTheBudget(t *testing.T) {
	var source, block strings.Builder
	for index := range 2000 {
		fmt.Fprintf(&source, "line %d %s\n", index, strings.Repeat("x", 60))
	}
	block.WriteString("path: big.txt\nfacts: a table\n")
	for index := 0; index < 2000; index += 200 {
		text := func(line int) string { return fmt.Sprintf("line %d %s", line, strings.Repeat("x", 60)) }
		fmt.Fprintf(&block, "from: %s\nto: %s\n", text(index), text(index+199))
	}
	read := digestReader(map[string]string{"big.txt": source.String()})
	for threshold, limit := range map[int64]int{0: 32000, 1 << 20: 32000, 60000: 15000} {
		got := filedigest.Render(block.String(), threshold, read)
		if len([]rune(got)) > limit+400 || !strings.Contains(got, "\n150  line 149 ") || strings.Contains(got, "\n151  ") || !strings.Contains(got, "not copied: lines ") || !strings.Contains(got, "1801-1950") {
			t.Errorf("threshold %d: %d characters", threshold, len(got))
		}
	}
}

func TestFileDigestTake(t *testing.T) {
	for name, tc := range map[string]struct{ answer, summary, block string }{
		"after":     {"Summary.\n<file_digest>\npath: a\n</file_digest>", "Summary.", "\npath: a\n"},
		"before":    {"<file_digest>path: a</file_digest>\nSummary.", "Summary.", "path: a"},
		"cut short": {"Summary.\n<file_digest>\npath: a", "Summary.", "\npath: a"},
		"none":      {"Summary.", "Summary.", ""},
	} {
		if summary, block := filedigest.Take(tc.answer); summary != tc.summary || block != tc.block {
			t.Errorf("%s: %q, %q", name, summary, block)
		}
	}
}

type digestBackend struct {
	turnScriptBackend
	asked []llm.SimpleCompletionRequest
}

func (b *digestBackend) StreamText(ctx context.Context, req llm.SimpleCompletionRequest, out io.Writer, opts llm.StreamOpts) (string, llm.UsageStats, error) {
	b.asked = append(b.asked, req)
	return b.turnScriptBackend.StreamText(ctx, req, out, opts)
}

func TestSummaryCarriesFileDigest(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	session := &chatstore.Session{Messages: []chatstore.Message{{Role: "user", Content: "Fix the cart"}}}
	session.Messages = append(session.Messages, chatstore.Message{Role: "tool", ToolCallID: "one", Content: digestSource})
	backend := &digestBackend{turnScriptBackend: turnScriptBackend{texts: []string{"The summary.\n<file_digest>\npath: cart.go\nfacts: Clear drops everything\nfrom: func (c *Cart) Clear() {\nto: }\n</file_digest>", "Updated summary."}}}
	deps := testDeps(session)
	deps.Backend = backend
	deps.ReadTextFile = digestReader(map[string]string{"cart.go": digestSource})
	body, err := commands.SummarizeBody(deps)
	if err != nil {
		t.Fatal(err)
	}
	text := chatstore.ConversationSummaryText(body)
	if !strings.HasPrefix(text, "The summary.\n\nFiles already read.") || !strings.Contains(text, "Clear drops everything\n```\n15  func (c *Cart) Clear() {\n16  \tc.Items = nil\n17  }\n```") || strings.Contains(body, "file_digest") {
		t.Fatalf("summary:\n%s", body)
	}
	if !strings.Contains(backend.asked[0].User, "<file_digest>") {
		t.Fatal("the digest was not requested")
	}
	chatstore.ApplyCompaction(session, body, time.Now())
	if _, err := commands.SummarizeBody(deps); err != nil {
		t.Fatal(err)
	}
	if next := backend.asked[1].User; !strings.Contains(next, "16  \tc.Items = nil") || !strings.Contains(next, "<file_digest>") {
		t.Fatal("the next summary does not see the previous digest")
	}
}

func TestSummaryWithoutFilesAsksForNoDigest(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	backend := &digestBackend{turnScriptBackend: turnScriptBackend{texts: []string{"The summary."}}}
	deps := testDeps(&chatstore.Session{Messages: []chatstore.Message{{Role: "user", Content: "hello"}}})
	deps.Backend = backend
	deps.ReadTextFile = digestReader(nil)
	if body, err := commands.SummarizeBody(deps); err != nil || strings.Contains(backend.asked[0].User, "file_digest") || strings.Contains(body, "Files already read") {
		t.Fatalf("%v\n%s", err, body)
	}
}

func TestAutomaticCompactionDigestRespectsFileAccess(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("hidden value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	backend := &turnScriptBackend{
		protocol: llm.ProtocolOpenAI,
		turns: []llm.AssistantTurnResult{
			{ToolCalls: []llm.AssistantToolCall{{ID: "tc1", Name: "shell", Arguments: shellEchoArgs()}}, Usage: llm.UsageStats{PromptTokens: 5000}},
			{Content: "done", FinishReason: llm.FinishReasonStop},
		},
		texts: []string{"The summary.\n<file_digest>\npath: cart.go\nfrom: func (c *Cart) Clear() {\nto: }\npath: " + outside + "\nfrom: hidden value\n</file_digest>"},
	}
	rt := newTurnLoopRuntime(t, backend, nil, func(r *agentruntime.Runtime) {
		r.EphemeralSession = true
		r.CompactionThresholdTokens = 4000
	})
	if err := os.WriteFile(filepath.Join(rt.ProjRoot, "cart.go"), []byte(digestSource), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rt.RunAgentTurnsForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	summary := backend.requests[1].Messages[0].Content
	if !strings.Contains(summary, "16  \tc.Items = nil") || strings.Contains(summary, "hidden value") {
		t.Fatalf("summary:\n%s", summary)
	}
}
