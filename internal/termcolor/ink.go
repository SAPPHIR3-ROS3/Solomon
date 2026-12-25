package termcolor

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

type ink struct {
	style         lipgloss.Style
	resolved      bool
	simple        bool
	profile       termenv.Profile
	before, after string
}

func newInk(style lipgloss.Style) ink { return ink{style: style} }

func inkPointer(style lipgloss.Style) *ink { return &ink{style: style} }

func (i *ink) Render(s string) string {
	if strings.ContainsAny(s, "\n\t") {
		return i.style.Render(s)
	}
	if profile := lipgloss.ColorProfile(); !i.resolved || i.profile != profile {
		i.before, i.after, i.resolved = strings.Cut(i.style.Render("x"), "x")
		i.simple = i.style.Render("x x") == i.before+"x x"+i.after
		i.profile = profile
	}
	if !i.simple {
		return i.style.Render(s)
	}
	return i.before + s + i.after
}
