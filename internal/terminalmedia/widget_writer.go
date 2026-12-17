package terminalmedia

import (
	"context"
	"io"
	"strings"
)

const (
	widgetFence    = "```widget"
	maxTrackedLine = 256
	maxWidgetLines = 4
)

// WidgetWriter passes streamed assistant text through, replacing each
// top-level ```widget block with the rendered widget once the block closes.
// Lines that might open a widget block are held back only until they diverge.
type WidgetWriter struct {
	ctx      context.Context
	out      io.Writer
	term     io.Writer
	scope    WidgetScope
	line     []byte
	held     bool
	inWidget bool
	body     []string
	fence    string
	opener   string
	pending  []byte
}

// NewWidgetWriter wraps out; term is the descriptor that decides preview options.
func NewWidgetWriter(ctx context.Context, out, term io.Writer, scope WidgetScope) *WidgetWriter {
	return &WidgetWriter{ctx: ctx, out: out, term: term, scope: scope, held: true}
}

func (w *WidgetWriter) Write(p []byte) (int, error) {
	for _, b := range p {
		w.writeByte(b)
	}
	return len(p), w.flush()
}

func (w *WidgetWriter) flush() error {
	if len(w.pending) == 0 {
		return nil
	}
	_, err := w.out.Write(w.pending)
	w.pending = w.pending[:0]
	return err
}

func (w *WidgetWriter) writeByte(b byte) {
	if !w.held {
		if b == '\n' {
			w.trackFence(string(w.line))
			w.held = true
			w.line = w.line[:0]
		} else if len(w.line) < maxTrackedLine {
			w.line = append(w.line, b)
		}
		w.pending = append(w.pending, b)
		return
	}
	if b != '\n' {
		w.line = append(w.line, b)
		if w.inWidget || w.fence == "" && couldOpenWidget(string(w.line)) {
			return
		}
		w.held = false
		w.pending = append(w.pending, w.line...)
		return
	}
	line := string(w.line)
	w.line = w.line[:0]
	trimmed := strings.TrimSpace(line)
	switch {
	case w.inWidget && isClosingFence(trimmed):
		w.inWidget = false
		w.render()
		return
	case w.inWidget && len(w.body) >= maxWidgetLines:
		w.abandonWidget(line + "\n")
		return
	case w.inWidget:
		w.body = append(w.body, line)
		return
	case w.fence == "" && isWidgetOpener(trimmed):
		w.inWidget, w.opener = true, line
		w.body = w.body[:0]
		return
	}
	w.trackFence(line)
	w.pending = append(w.pending, line+"\n"...)
}

// Close flushes an unfinished widget block as plain text.
func (w *WidgetWriter) Close() error {
	if w.inWidget && w.held && isClosingFence(strings.TrimSpace(string(w.line))) {
		w.inWidget, w.line = false, w.line[:0]
		w.render()
		return w.flush()
	}
	tail := ""
	if w.held {
		tail = string(w.line)
	}
	if w.inWidget {
		w.abandonWidget(tail)
	} else {
		w.pending = append(w.pending, tail...)
	}
	w.line, w.held = w.line[:0], true
	return w.flush()
}

// abandonWidget emits a block that is not a widget embed as ordinary text.
func (w *WidgetWriter) abandonWidget(tail string) {
	w.pending = append(w.pending, w.opener+"\n"...)
	for _, line := range w.body {
		w.pending = append(w.pending, line+"\n"...)
	}
	w.pending = append(w.pending, tail...)
	w.inWidget, w.body, w.fence = false, nil, "```"
	if isClosingFence(strings.TrimSpace(tail)) {
		w.fence = ""
	}
}

func (w *WidgetWriter) render() {
	if w.flush() != nil {
		return
	}
	id := ""
	for _, line := range w.body {
		if id = strings.TrimSpace(line); id != "" {
			break
		}
	}
	WriteWidget(w.ctx, w.out, w.term, w.scope, id)
}

func (w *WidgetWriter) trackFence(line string) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return
	}
	for _, marker := range []string{"```", "~~~"} {
		if !strings.HasPrefix(trimmed, marker) {
			continue
		}
		if w.fence == "" {
			w.fence = marker
		} else if w.fence == marker && strings.Trim(strings.TrimSpace(trimmed), marker[:1]) == "" {
			w.fence = ""
		}
		return
	}
}

func couldOpenWidget(partial string) bool {
	rest := strings.TrimLeft(partial, " ")
	if len(partial)-len(rest) > 3 {
		return false
	}
	trimmed := strings.ToLower(rest)
	if len(trimmed) <= len(widgetFence) {
		return strings.HasPrefix(widgetFence, trimmed)
	}
	return strings.HasPrefix(trimmed, widgetFence) && (trimmed[len(widgetFence)] == ' ' || trimmed[len(widgetFence)] == '\t' || trimmed[len(widgetFence)] == '\r')
}

// isWidgetOpener matches the info string "widget", case-insensitively, like the GUI.
func isWidgetOpener(trimmed string) bool {
	fields := strings.Fields(trimmed)
	return len(fields) > 0 && strings.EqualFold(fields[0], widgetFence)
}

func isClosingFence(trimmed string) bool {
	return len(trimmed) >= 3 && strings.Trim(trimmed, "`") == ""
}
