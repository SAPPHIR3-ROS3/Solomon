package test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/terminalmedia"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

func streamThroughWidgetWriter(t *testing.T, scope terminalmedia.WidgetScope, text string) string {
	t.Helper()
	var out bytes.Buffer
	writer := terminalmedia.NewWidgetWriter(context.Background(), &out, &out, scope)
	for i := range len(text) {
		if _, err := writer.Write([]byte{text[i]}); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestWidgetWriterReplacesWidgetBlocksOnly(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	widget, err := widgets.Create(widgetTestProject, "chat-1", widgets.Details{Title: "Foxes", Intent: "Show a sample"}, []string{writeWidgetTestImage(t, t.TempDir(), "fox.png")}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	scope := terminalmedia.WidgetScope{ProjectHex: widgetTestProject, ChatID: "chat-1"}

	plain := "Hello `code` and ``inline``\n```go\nfmt.Println(1)\n```\nbye"
	if got := streamThroughWidgetWriter(t, scope, plain); got != plain {
		t.Fatalf("plain text must pass through unchanged, got %q", got)
	}
	if got := streamThroughWidgetWriter(t, scope, "~~~\n```widget\n"+widget.ID+"\n```\n~~~\n"); !strings.Contains(got, "```widget") {
		t.Fatalf("a widget fence inside another fence must stay text, got %q", got)
	}

	got := streamThroughWidgetWriter(t, scope, "Here:\n\n```widget\n"+widget.ID+"\n```\nDone.\n")
	if strings.Contains(got, "```") || !strings.Contains(got, "Foxes · 1 image") || !strings.Contains(got, "Image: fox.png") || !strings.HasSuffix(got, "Done.\n") {
		t.Fatalf("expected the widget to be rendered in place, got %q", got)
	}
	if got := streamThroughWidgetWriter(t, scope, "End:\n```widget\n"+widget.ID+"\n```"); !strings.Contains(got, "/widget "+widget.ID) {
		t.Fatalf("a closing fence at the end of the stream must render, got %q", got)
	}
	if got := streamThroughWidgetWriter(t, scope, "```widget\n"+widget.ID+"\n"); got != "```widget\n"+widget.ID+"\n" {
		t.Fatalf("an unfinished block must be flushed as text, got %q", got)
	}
	if got := streamThroughWidgetWriter(t, scope, "```Widget gallery\n"+widget.ID+"\n```\n"); !strings.Contains(got, "Foxes · 1 image") {
		t.Fatalf("the opener must match like the GUI, got %q", got)
	}
	long := "```widget\na\nb\nc\nd\ne\n```\nafter\n```widget\n" + widget.ID + "\n```\n"
	if got := streamThroughWidgetWriter(t, scope, long); !strings.HasPrefix(got, "```widget\na\nb\nc\nd\ne\n```\nafter\n") || !strings.Contains(got, "Foxes · 1 image") {
		t.Fatalf("a long block must pass through as text and later widgets still render, got %q", got)
	}
	if got := streamThroughWidgetWriter(t, scope, "```widget\n00000000\n```\n"); !strings.Contains(got, "does not exist") {
		t.Fatalf("expected a missing-widget notice, got %q", got)
	}
}

func TestTerminalStripLayout(t *testing.T) {
	if terminalmedia.StripCapacity(80) != 4 || terminalmedia.StripCapacity(10) != 1 {
		t.Fatalf("unexpected capacities %d %d", terminalmedia.StripCapacity(80), terminalmedia.StripCapacity(10))
	}
	if terminalmedia.VisibleWidth("\x1b[38;2;1;2;3m▌▐\x1b[0m") != 2 {
		t.Fatal("ANSI sequences must not count as columns")
	}
	rows := terminalmedia.JoinTiles([][]string{{"\x1b[31m██\x1b[0m"}, {"ab"}})
	if len(rows) != 8 || terminalmedia.VisibleWidth(rows[0]) != 16+2+2 {
		t.Fatalf("unexpected joined rows %q", rows)
	}
	widget := widgets.Widget{Title: "Foxes", Items: make([]widgets.Item, 3), CreatedAt: time.Date(2026, 12, 17, 15, 42, 0, 0, time.Local)}
	if got := terminalmedia.WidgetHeader(widget); got != "▣ Foxes · 3 images · 17 Dec 15:42" {
		t.Fatalf("unexpected header %q", got)
	}
}

func TestCarouselKeys(t *testing.T) {
	cases := []struct {
		r    rune
		seq  string
		step int
		done bool
	}{
		{seq: "\x1b[D", step: -1}, {seq: "\x1b[C", step: 1}, {seq: "\x1bOC", step: 1},
		{r: 'h', step: -1}, {r: 'l', step: 1}, {r: ' ', step: 1},
		{seq: "\x1b", done: true}, {r: 'q', done: true}, {r: '\r', done: true}, {r: 3, done: true},
		{r: 'x'}, {seq: "\x1b[A"},
	}
	for _, c := range cases {
		step, done := terminalmedia.CarouselStep(c.r, c.seq)
		if step != c.step || done != c.done {
			t.Fatalf("key %q %q: got %d %v", c.r, c.seq, step, done)
		}
	}
	if terminalmedia.CarouselHint(1) != "q close" || !strings.Contains(terminalmedia.CarouselHint(2), "← →") {
		t.Fatal("unexpected carousel hints")
	}
}

func TestWidgetSlashCommandParsesArguments(t *testing.T) {
	var gotID string
	var gotStart int
	deps := commands.Deps{BrowseWidget: func(id string, start int) error { gotID, gotStart = id, start; return nil }}
	if err := commands.Widget(deps, []string{"/widget", "7f3a91c2", "3"}); err != nil || gotID != "7f3a91c2" || gotStart != 3 {
		t.Fatalf("unexpected dispatch %q %d %v", gotID, gotStart, err)
	}
	if err := commands.Widget(deps, []string{"/widget"}); err == nil {
		t.Fatal("expected usage error")
	}
	if err := commands.Widget(deps, []string{"/widget", "7f3a91c2", "0"}); err == nil {
		t.Fatal("expected item number error")
	}
}
