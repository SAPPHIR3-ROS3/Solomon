package test

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"solomon-tui-prototypes/surface"
)

var surfaceParts = []string{
	"a", "Word", " ", "  ", "-", "hello world", "\n", "\n\n", "\t", "\r\n", "\r", "\x7f", "\v", "─", "│╭", "▏", "█", "⠋", "·", "…", "—", "è", "ñ", "e\u0301", "è\u0301", "─\ufe0f",
	"日本", "👍🏽", "👨‍👩‍👧", "🇮🇹", "©", "\u00a0", "\u200b", "\u00ad", "\xff",
	"\x1b[1m", "\x1b[38;2;1;2;3m", "\x1b[0m", "\x1b[m", "\x1b[39m", "\x1b[2K", "\x1b[?25l", "\x1b[", "\x1b",
	"\x1b[1;38;5;12mstyled\x1b[0m", "\x1b]777;zone;start;a:1\x1b\\", "\x1b]777;zone;end;a:1\x1b\\", "\x1b]8;;http://x\x1b\\", "\x1b]8;;\x1b\\", "\x1b]0;t\a",
}

func surfaceSample(random *rand.Rand, simple bool) string {
	var out strings.Builder
	for range random.Intn(14) {
		part := surfaceParts[random.Intn(len(surfaceParts))]
		if simple && random.Intn(3) > 0 {
			part = []string{"text ", "\n", "─", "\x1b[1mbold\x1b[0m", "\x1b[0m", "word"}[random.Intn(6)]
		}
		out.WriteString(part)
	}
	return out.String()
}

func TestSurfaceMatchesLipgloss(t *testing.T) {
	previous := lipgloss.ColorProfile()
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })
	random := rand.New(rand.NewSource(1))
	for _, profile := range []termenv.Profile{termenv.Ascii, termenv.ANSI, termenv.ANSI256, termenv.TrueColor} {
		lipgloss.SetColorProfile(profile)
		for i := range 30000 {
			body := surfaceSample(random, i%4 != 0)
			width, height := random.Intn(30)-1, random.Intn(6)-1
			if got, want := surface.Width(body), lipgloss.Width(body); got != want {
				t.Fatalf("Width(%q) = %d, want %d", body, got, want)
			}
			w, h := max(1, width), max(1, height)
			if got, want := surface.Fit(body, width, height), lipgloss.NewStyle().Width(w).Height(h).MaxWidth(w).MaxHeight(h).Render(body); got != want {
				t.Fatalf("Fit(%q, %d, %d)\n got %q\nwant %q", body, width, height, got, want)
			}
			if got, want := surface.Block(body, width), lipgloss.NewStyle().Width(width).Render(body); got != want {
				t.Fatalf("Block(%q, %d)\n got %q\nwant %q", body, width, got, want)
			}
			if got, want := surface.Indent(body, width), lipgloss.NewStyle().MarginLeft(width).Render(body); got != want {
				t.Fatalf("Indent(%q, %d)\n got %q\nwant %q", body, width, got, want)
			}
			if got, want := strings.Join(surface.Hardwrap(body, w), "\n"), ansi.Hardwrap(body, w, true); got != want {
				t.Fatalf("Hardwrap(%q, %d)\n got %q\nwant %q", body, w, got, want)
			}
			color, bold := []string{"#174875", "#ffc704", "", "7", "bogus"}[random.Intn(5)], random.Intn(2) == 0
			if got, want := surface.Paint(body, color, bold), lipgloss.NewStyle().Bold(bold).Foreground(lipgloss.Color(color)).Render(body); got != want {
				t.Fatalf("Paint(%q, %q, %t)\n got %q\nwant %q", body, color, bold, got, want)
			}
		}
	}
}

func TestSurfaceWidthMatchesEveryRunePair(t *testing.T) {
	neighbours := []rune{'a', 'è', '─', '↑', '●', '✓', '…', '\u0301', '\ufe0f', '\u200d', '👍', '日'}
	for r := rune(0x80); r < 0x3000; r++ {
		for _, next := range neighbours {
			for _, value := range []string{string(r) + string(next), string(next) + string(r)} {
				if got, want := surface.Width(value), lipgloss.Width(value); got != want {
					t.Fatalf("Width(%q %U) = %d, want %d", value, []rune(value), got, want)
				}
			}
		}
	}
}
