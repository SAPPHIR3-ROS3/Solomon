package surface

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func Fit(body string, width, height int) string {
	width, height = max(1, width), max(1, height)
	if result, ok := padded(body, width, height); ok {
		return result
	}
	return lipgloss.NewStyle().Width(width).Height(height).MaxWidth(width).MaxHeight(height).Render(body)
}

func Block(body string, width int) string {
	if width > 0 {
		if result, ok := padded(body, width, 0); ok {
			return result
		}
	}
	return lipgloss.NewStyle().Width(width).Render(body)
}

func Indent(body string, left int) string {
	if strings.ContainsAny(body, "\t\r") {
		return lipgloss.NewStyle().MarginLeft(left).Render(body)
	}
	margin := strings.Repeat(" ", max(0, left))
	if !strings.Contains(body, "\n") {
		return margin + body
	}
	return aligned(strings.Split(body, "\n"), margin)
}

func aligned(lines []string, margin string) string {
	widths, widest, size := make([]int, len(lines)), 0, 0
	for i, line := range lines {
		widths[i] = lineWidth(line)
		widest = max(widest, widths[i])
		size += len(line)
	}
	var out strings.Builder
	out.Grow(size + len(lines)*(len(margin)+widest/2+1))
	for i, line := range lines {
		if i > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(margin)
		out.WriteString(line)
		pad(&out, widest-widths[i])
	}
	return out.String()
}

func Hardwrap(body string, width int) []string {
	lines := strings.Split(body, "\n")
	fits := true
	for _, line := range lines {
		used, measured := simpleWidth(line)
		if measured < len(line) && !terminated(line[measured:]) {
			return strings.Split(ansi.Hardwrap(body, width, true), "\n")
		}
		fits = fits && measured == len(line) && used <= width
	}
	if fits {
		return lines
	}
	result := make([]string, 0, len(lines)+4)
	for _, line := range lines {
		if used, measured := simpleWidth(line); measured == len(line) && used <= width {
			result = append(result, line)
		} else {
			result = append(result, strings.Split(ansi.Hardwrap(line, width, true), "\n")...)
		}
	}
	return result
}

func terminated(line string) bool {
	if !utf8.ValidString(line) {
		return false
	}
	for i := 0; i < len(line); {
		if line[i] != '\x1b' {
			i++
			continue
		}
		if i = sequenceEnd(line, i); i < 0 {
			return false
		}
	}
	return true
}

func padded(body string, width, height int) (string, bool) {
	var out strings.Builder
	out.Grow(len(body) + width)
	for row := 0; height == 0 || row < height; {
		line, rest, more := strings.Cut(body, "\n")
		if !settled(line) {
			return "", false
		}
		used, measured := simpleWidth(line)
		if row > 0 {
			out.WriteByte('\n')
		}
		if measured == len(line) && used <= width {
			out.WriteString(line)
			pad(&out, width-used)
			row++
		} else {
			wrapped := strings.Split(lipgloss.NewStyle().Width(width).Render(line), "\n")
			if lineWidth(wrapped[0]) != width {
				return "", false
			}
			if height > 0 && len(wrapped) > height-row {
				wrapped = wrapped[:height-row]
			}
			out.WriteString(strings.Join(wrapped, "\n"))
			row += len(wrapped)
		}
		if !more {
			for ; row < height; row++ {
				out.WriteByte('\n')
				pad(&out, width)
			}
			break
		}
		body = rest
	}
	return out.String(), true
}

func settled(line string) bool {
	clean := true
	for i := 0; i < len(line); {
		c := line[i]
		if c == '\x1b' {
			end := sequenceEnd(line, i)
			if end < 0 {
				return false
			}
			token := line[i:end]
			if token[1] == ']' {
				if strings.HasPrefix(token[2:], "8;") {
					return false
				}
			} else if token[end-i-1] == 'm' {
				clean = token == "\x1b[0m" || token == "\x1b[m"
			}
			i = end
			continue
		}
		if c < ' ' || c == 0x7f {
			return false
		}
		i++
	}
	return clean
}
