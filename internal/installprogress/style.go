package installprogress

import (
	"io"
	"os"
	"runtime"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

type glyphs struct {
	brand, done, skipped, failed, attention, pending, filled, empty string
	spinner                                                         []string
}

type style struct {
	accent, rest, muted, strong, ok, bad, warn, title, version lipgloss.Style

	band   bool
	glyphs glyphs
}

var unicodeGlyphs = glyphs{
	brand: "◆", done: "✓", skipped: "–", failed: "✗", attention: "!", pending: "·", filled: "━", empty: "─",
	spinner: []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
}

var consoleGlyphs = glyphs{
	brand: "■", done: "√", skipped: "-", failed: "×", attention: "!", pending: "·", filled: "█", empty: "░",
	spinner: []string{"|", "/", "-", "\\"},
}

func newStyle(out io.Writer, profile termenv.Profile) style {
	renderer := lipgloss.NewRenderer(out)
	renderer.SetColorProfile(profile)
	color := func(trueColor, extended, basic string) lipgloss.Style {
		return renderer.NewStyle().Foreground(lipgloss.CompleteColor{TrueColor: trueColor, ANSI256: extended, ANSI: basic})
	}
	banner := renderer.NewStyle().Background(lipgloss.Color("#082A54"))
	return style{
		accent:  color("#3B8FD1", "117", "12"),
		rest:    color("#174875", "240", "8"),
		muted:   color("#808080", "244", "8"),
		strong:  renderer.NewStyle().Bold(true),
		ok:      color("#2EA97D", "36", "2"),
		bad:     color("#E5534B", "167", "1"),
		warn:    color("#D9A21B", "178", "3"),
		title:   banner.Bold(true).Foreground(lipgloss.Color("#E8E5DF")),
		version: banner.Foreground(lipgloss.Color("#86C9F2")),
		band:    profile == termenv.TrueColor,
		glyphs:  terminalGlyphs(),
	}
}

func terminalGlyphs() glyphs {
	if runtime.GOOS == "windows" && os.Getenv("WT_SESSION") == "" {
		return consoleGlyphs
	}
	return unicodeGlyphs
}
