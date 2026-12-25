package sidebar

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/tui/interaction"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const maxIcons = 4

type Palette struct{ Ink, Muted, Accent, Live, Border string }

type View struct {
	State   State
	Current string
	Colors  Palette
	Now     time.Time
	Width   int
	Height  int
}

func bodyHeight(height int) int { return max(1, height-4) }

func paint(value, color string) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(value)
}

func strong(value, color string) string {
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(color)).Render(value)
}

func pair(left, right string, width int) string {
	left = ansi.Truncate(left, max(0, width-ansi.StringWidth(right)-1), "…")
	return left + strings.Repeat(" ", max(0, width-ansi.StringWidth(left)-ansi.StringWidth(right))) + right
}

func Age(at, now time.Time) string {
	if at.IsZero() {
		return ""
	}
	minutes := max(0, int(now.Sub(at).Minutes()))
	switch {
	case minutes < 1:
		return "now"
	case minutes < 60:
		return fmt.Sprintf("%dm", minutes)
	case minutes < 24*60:
		return fmt.Sprintf("%dh", minutes/60)
	}
	return fmt.Sprintf("%dd", minutes/(24*60))
}

func Icons(providers []string) string {
	if len(providers) == 0 {
		return ""
	}
	shown := providers
	if len(shown) > maxIcons {
		shown = shown[:1]
	}
	var icons strings.Builder
	for _, provider := range shown {
		icon := '○'
		for _, letter := range provider {
			if letter = unicode.ToUpper(letter); letter >= 'A' && letter <= 'Z' {
				icon = 'Ⓐ' + letter - 'A'
			}
			break
		}
		icons.WriteRune(icon)
	}
	if len(providers) > maxIcons {
		return fmt.Sprintf("%s %d", icons.String(), len(providers))
	}
	return icons.String()
}

func (v View) Render() string {
	inner := max(1, v.Width-3)
	lines := []string{pair(strong("PROJECTS", v.Colors.Muted), paint(v.State.Data.Version, v.Colors.Muted), inner), ""}
	var body []string
	for _, row := range v.State.Rows() {
		body = append(body, v.row(row, inner)...)
	}
	if len(body) == 0 {
		label := "Loading chats…"
		if v.State.Loaded {
			label = "No saved chats"
		} else if v.State.Notice != "" {
			label = ""
		}
		body = []string{paint(label, v.Colors.Muted)}
	}
	notice := strings.Split(ansi.Wrap(clean(v.State.Notice), inner, ""), "\n")
	if v.State.Notice == "" {
		notice = nil
	}
	notice = notice[:min(3, len(notice))]
	height := max(1, bodyHeight(v.Height)-max(0, len(notice)-1))
	top := min(max(0, v.State.Scroll), max(0, len(body)-height))
	body = body[top:min(len(body), top+height)]
	lines = append(lines, body...)
	for len(lines) < v.Height-1-max(1, len(notice)) {
		lines = append(lines, "")
	}
	lines = append(lines, "")
	if len(notice) > 0 {
		for _, line := range notice {
			lines = append(lines, paint(line, v.Colors.Accent))
		}
	} else if v.State.Focused {
		hint := "↑↓ · enter open · esc back"
		if v.State.Data.Version != "v1" {
			hint = "↑↓ · enter · c complete · esc"
		}
		lines = append(lines, paint(ansi.Truncate(hint, inner, "…"), v.Colors.Muted))
	} else {
		lines = append(lines, "")
	}
	for index, line := range lines {
		lines[index] = " " + line + strings.Repeat(" ", max(0, inner-ansi.StringWidth(line))) + " " + paint("│", v.Colors.Border)
	}
	return strings.Join(lines, "\n")
}

func (v View) row(row Row, width int) []string {
	selected := v.State.Focused && row.Key() == v.State.Cursor
	marker := "  "
	if selected {
		marker = paint("› ", v.Colors.Accent)
	}
	color := v.Colors.Ink
	if selected || row.Kind == Chat && row.Chat == v.Current {
		color = v.Colors.Accent
	}
	zone := func(value string) string { return interaction.Mark("sidebar:open:"+row.Key(), value) }
	arrow := "▾ "
	if row.Folded {
		arrow = "▸ "
	}
	switch row.Kind {
	case Project:
		status := ""
		if row.Awaiting {
			status = paint("●", v.Colors.Accent)
		}
		return []string{zone(pair(strings.TrimSuffix(marker, "  ")+paint(arrow, v.Colors.Muted)+strong(row.Title, color), status, width))}
	case Completed:
		title := strings.TrimSuffix(marker, "  ") + paint(arrow, v.Colors.Muted) + strong(row.Title, color)
		return []string{paint(strings.Repeat("─", width), v.Colors.Border), zone(pair(title, paint(fmt.Sprint(row.Count), v.Colors.Muted), width))}
	case More:
		return []string{zone(marker + paint(row.Title, v.Colors.Muted))}
	}
	left := marker
	if row.Awaiting {
		left += paint("● ", v.Colors.Accent)
	} else if row.Working {
		left += paint("● ", v.Colors.Live)
	}
	left += paint(row.Title, color)
	age := Age(row.At, v.Now)
	if row.Pinned {
		age = "pin"
	}
	if row.Done {
		reopen := interaction.Mark("sidebar:complete:"+row.Key(), paint(" ↺", v.Colors.Muted))
		label := paint(ansi.Truncate(row.Detail, 10, "…")+" "+age, v.Colors.Muted)
		return []string{zone(pair(left, label, width-2)) + reopen}
	}
	lines := []string{zone(pair(left, paint(age, v.Colors.Muted), width))}
	if row.Height() == 1 {
		return lines
	}
	complete := ""
	if !row.Pinned {
		complete = paint("✓ Complete", v.Colors.Border)
	}
	if row.CanComplete() {
		complete = interaction.Mark("sidebar:complete:"+row.Key(), paint("✓ Complete", v.Colors.Muted))
	}
	return append(lines, pair("  "+paint(Icons(row.Subagents), v.Colors.Ink), complete, width))
}
