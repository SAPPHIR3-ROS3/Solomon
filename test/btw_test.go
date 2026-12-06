package test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/btw"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/btw/listener"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
)

func TestParseBtwSubmit(t *testing.T) {
	t.Parallel()
	cases := []struct {
		line string
		want string
		ok   bool
	}{
		{"/btw what is this?", "what is this?", true},
		{"/btw  spaced  ", "spaced", true},
		{"/summarize", "", false},
		{"/btw", "", false},
		{"/btw ", "", false},
	}
	for _, tc := range cases {
		got, ok := listener.ParseSubmit(tc.line)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("ParseSubmit(%q) = (%q, %v), want (%q, %v)", tc.line, got, ok, tc.want, tc.ok)
		}
	}
}

type muxTestWriter struct {
	fd uintptr
}

func (w muxTestWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w muxTestWriter) Fd() uintptr                 { return w.fd }

type discardMuxTestWriter struct{}

func (discardMuxTestWriter) Write(p []byte) (int, error) { return len(p), nil }

func TestOutputMuxTerminalFD(t *testing.T) {
	const want = uintptr(42)
	mux := btw.NewOutputMux(muxTestWriter{fd: want})

	got, ok := mux.TerminalFD()
	if !ok || got != want {
		t.Fatalf("TerminalFD() = (%d, %t), want (%d, true)", got, ok, want)
	}
}

func TestOutputMuxTerminalFDWithoutDescriptor(t *testing.T) {
	mux := btw.NewOutputMux(discardMuxTestWriter{})

	if got, ok := mux.TerminalFD(); ok || got != 0 {
		t.Fatalf("TerminalFD() = (%d, %t), want (0, false)", got, ok)
	}
}

func TestOutputMuxBufferAndFlushBurst(t *testing.T) {
	t.Parallel()
	var live bytes.Buffer
	mux := btw.NewOutputMux(&live)
	if _, err := mux.Write([]byte("live")); err != nil {
		t.Fatal(err)
	}
	if live.String() != "live" {
		t.Fatalf("live = %q", live.String())
	}
	mux.SetBufferMain()
	if _, err := mux.Write([]byte("buf")); err != nil {
		t.Fatal(err)
	}
	if live.String() != "live" {
		t.Fatalf("buffered write leaked: %q", live.String())
	}
	if _, err := mux.Live().Write([]byte("side")); err != nil {
		t.Fatal(err)
	}
	if live.String() != "liveside" {
		t.Fatalf("live writer = %q", live.String())
	}
	mux.FlushBurst()
	if live.String() != "livesidebuf" {
		t.Fatalf("after flush = %q", live.String())
	}
	if mux.Buffering() {
		t.Fatal("expected live mode after flush")
	}
}

func TestPrintBtwSeparatorSized(t *testing.T) {
	// termcolor.Init changes the process-wide renderer; keep this test serial.
	var buf bytes.Buffer
	termcolor.Init(termcolor.InitOptions{Out: &buf, ForceColor: true})
	const termW = 90
	termcolor.PrintBtwSeparatorSized(&buf, termW)
	line := strings.TrimSpace(buf.String())
	want := termcolor.ChatSeparatorVisibleWidth(termW)
	if plainLen(line) != want {
		t.Fatalf("separator visible width = %d, want %d: %q", plainLen(line), want, line)
	}
	if !strings.Contains(line, "━") {
		t.Fatalf("expected heavy horizontal rule in %q", line)
	}
	raw := buf.String()
	if strings.Contains(raw, "\x1b[1;") || strings.Contains(raw, "\x1b[1m") {
		t.Fatalf("btw separator should not use bold gold styling: %q", raw)
	}
}

func TestCompleteMessagesTrimsIncompleteAssistantTools(t *testing.T) {
	t.Parallel()
	msgs := []chatstore.Message{
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "ok", ToolCalls: []chatstore.ToolCall{{ID: "t1", Name: "readFile"}}},
	}
	got := btw.CompleteMessages(msgs)
	if len(got) != 1 || got[0].Role != "user" {
		t.Fatalf("got %d messages, want user-only tail trimmed: %+v", len(got), got)
	}
}

func TestCompleteMessagesKeepsResolvedTools(t *testing.T) {
	t.Parallel()
	msgs := []chatstore.Message{
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "ok", ToolCalls: []chatstore.ToolCall{{ID: "t1", Name: "readFile"}}},
		{Role: "tool", ToolCallID: "t1", Content: `{"ok":true}`},
	}
	got := btw.CompleteMessages(msgs)
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
}

func TestCompleteMessagesKeepsAssistantWithoutTools(t *testing.T) {
	t.Parallel()
	msgs := []chatstore.Message{
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "done"},
	}
	got := btw.CompleteMessages(msgs)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
}
