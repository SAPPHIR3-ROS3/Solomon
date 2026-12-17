package terminalmedia

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagepreview"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
	"golang.org/x/term"
)

const (
	EnterFullscreen = "\x1b[?1049h\x1b[?25l"
	LeaveFullscreen = "\x1b[?25h\x1b[?1049l"
	clearScreen     = "\x1b[H\x1b[2J"
)

// PreviewsEnabled reports whether media previews are drawn on w.
func PreviewsEnabled(w io.Writer) bool {
	return enabled(w)
}

// IsTerminal reports whether w writes to an interactive terminal.
func IsTerminal(w io.Writer) bool {
	fd, ok := terminalFD(w)
	return ok && term.IsTerminal(int(fd))
}

func terminalSize(w io.Writer) (int, int) {
	if fd, ok := terminalFD(w); ok {
		if width, height, err := term.GetSize(int(fd)); err == nil && width > 0 && height > 0 {
			return width, height
		}
	}
	return 80, 24
}

// WriteSlide redraws the whole screen with item index of a widget, centered,
// between a header and a key hint, like the GUI lightbox.
func WriteSlide(ctx context.Context, w io.Writer, widget widgets.Widget, contents [][]byte, index int) {
	width, height := terminalSize(w)
	item := widget.Items[index]
	var b strings.Builder
	b.WriteString(clearScreen)
	header := fmt.Sprintf("%d/%d · %s", index+1, len(widget.Items), item.Name)
	if item.Width > 0 {
		header += fmt.Sprintf(" · %d×%d", item.Width, item.Height)
	}
	if widget.Title != "" {
		header = widget.Title + " · " + header
	}
	b.WriteString(" " + safe(header) + "\n\n")
	opts := Options(w)
	opts.Width = max(1, min(240, width-2))
	opts.Height = max(1, min(160, height-4))
	var rows []string
	img, err := DecodeItem(contents[index])
	if err == nil {
		err = imagepreview.Render(ctx, img, opts, func(row string) error {
			rows = append(rows, row)
			return nil
		})
	}
	if err != nil {
		b.WriteString(" Preview unavailable: " + safe(err.Error()) + "\n")
	}
	pad := ""
	if len(rows) > 0 {
		pad = strings.Repeat(" ", max(0, (width-VisibleWidth(rows[0]))/2))
	}
	for _, row := range rows {
		b.WriteString(pad + row + "\n")
	}
	fmt.Fprintf(&b, "\x1b[%d;1H %s", height, CarouselHint(len(widget.Items)))
	_, _ = io.WriteString(w, b.String())
}

// CarouselHint is the footer of the fullscreen viewer.
func CarouselHint(count int) string {
	if count > 1 {
		return "← → browse · q close"
	}
	return "q close"
}

// CarouselStep maps a key to an index move: -1, +1, 0 to ignore, or done.
func CarouselStep(r rune, seq string) (step int, done bool) {
	switch seq {
	case "\x1b[D", "\x1bOD":
		return -1, false
	case "\x1b[C", "\x1bOC":
		return 1, false
	case "\x1b":
		return 0, true
	}
	if seq != "" {
		return 0, false
	}
	switch r {
	case 'h', 'a':
		return -1, false
	case 'l', 'd', ' ':
		return 1, false
	case 'q', 'Q', '\r', '\n', 3, 4:
		return 0, true
	}
	return 0, false
}
