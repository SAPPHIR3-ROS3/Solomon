package surface

import (
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

type ink struct {
	profile termenv.Profile
	color   string
	bold    bool
}

type wrapper struct{ before, after string }

var wrappers sync.Map

func Paint(value, color string, bold bool) string {
	key := ink{lipgloss.ColorProfile(), color, bold}
	found, ok := wrappers.Load(key)
	if !ok {
		before, after, _ := strings.Cut(lipgloss.NewStyle().Bold(bold).Foreground(lipgloss.Color(color)).Render("x"), "x")
		found, _ = wrappers.LoadOrStore(key, wrapper{before, after})
	}
	style := found.(wrapper)
	if strings.Contains(value, "\t") {
		value = strings.ReplaceAll(value, "\t", "    ")
	}
	if !strings.Contains(value, "\n") {
		return style.before + value + style.after
	}
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	for i := range lines {
		lines[i] = style.before + lines[i] + style.after
	}
	return aligned(lines, "")
}

const blanks = "                                                                                                                                "

func pad(out *strings.Builder, count int) {
	for ; count > len(blanks); count -= len(blanks) {
		out.WriteString(blanks)
	}
	if count > 0 {
		out.WriteString(blanks[:count])
	}
}
