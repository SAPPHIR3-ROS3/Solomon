package installprogress

import (
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

const (
	hideCursor = "\x1b[?25l"
	showCursor = "\x1b[?25h"
	clearDown  = "\r\x1b[J"
	maxWidth   = 72
	barWidth   = 20
	nameWidth  = 24
)

func (v *View) print(text string) {
	_, _ = io.WriteString(v.out, text)
}

func (v *View) printLines(lines ...string) {
	if len(lines) == 0 {
		return
	}
	v.erase()
	v.print(strings.Join(lines, "\n") + "\n")
}

func (v *View) erase() {
	if v.drawn {
		v.drawn = false
		v.print(clearDown)
	}
}

func (v *View) width() int {
	columns, _ := v.size()
	return max(1, min(maxWidth, columns-1))
}

func (v *View) justify(left, right string) string {
	width := v.width()
	room := width - ansi.StringWidth(right) - 2
	if room < width/3 {
		return ansi.Truncate(left, width, "…")
	}
	left = ansi.Truncate(left, room, "…")
	return left + strings.Repeat(" ", width-ansi.StringWidth(left)-ansi.StringWidth(right)) + right
}

func (v *View) row(glyph, name, note string) string {
	return v.justify("  "+glyph+" "+name, note)
}

func (v *View) header() []string {
	title, version := v.options.Title, v.options.Version
	lines := []string{""}
	if v.style.band {
		width := v.width()
		inner := max(1, width-ansi.StringWidth(version)-4)
		title = ansi.Truncate(title, inner, "…")
		gap := strings.Repeat(" ", max(0, inner-ansi.StringWidth(title)))
		lines = append(lines, v.style.title.Render("  "+title+gap)+v.style.version.Render(version+"  "))
	} else {
		lines = append(lines, v.justify(v.style.accent.Render(v.style.glyphs.brand)+" "+v.style.strong.Render(title), v.style.muted.Render(version)))
	}
	if v.options.Info != "" {
		lines = append(lines, v.style.muted.Render(ansi.Truncate("  "+v.options.Info, v.width(), "…")))
	}
	return lines
}

func (v *View) facts(facts []Fact) []string {
	names, values := 0, 0
	for _, fact := range facts {
		names = max(names, ansi.StringWidth(fact.Name))
		if fact.Note != "" {
			values = max(values, ansi.StringWidth(fact.Value))
		}
	}
	var lines []string
	previous := ""
	for _, fact := range facts {
		if fact.Value == "" {
			continue
		}
		name := fact.Name
		if name == previous {
			name = ""
		}
		previous = fact.Name
		line := "  " + v.style.muted.Render(fmt.Sprintf("%-*s", names+2, name)) + fact.Value
		if fact.Note != "" {
			line += strings.Repeat(" ", values-ansi.StringWidth(fact.Value)+2) + v.style.muted.Render(fact.Note)
		}
		lines = append(lines, line)
	}
	return lines
}

func (v *View) draw() {
	if v.closed || v.suspended {
		return
	}
	lines := v.live()
	if len(lines) == 0 {
		return
	}
	var frame strings.Builder
	frame.WriteByte('\r')
	for index, line := range lines {
		if index > 0 {
			frame.WriteByte('\n')
		}
		frame.WriteString(line + "\x1b[K")
	}
	frame.WriteString("\x1b[J\r")
	if len(lines) > 1 {
		fmt.Fprintf(&frame, "\x1b[%dA", len(lines)-1)
	}
	v.print(frame.String())
	v.drawn = true
}

func (v *View) live() []string {
	var lines []string
	if v.active != nil {
		lines = v.activeLines()
	}
	_, rows := v.size()
	limit := max(3, rows-2)
	group := v.group
	for index, pending := range v.pending {
		var next []string
		if pending.group != group {
			group = pending.group
			next = append(next, "", v.style.strong.Render("  "+group))
		}
		next = append(next, v.style.muted.Render(ansi.Truncate("  "+v.style.glyphs.pending+" "+pending.name, v.width(), "…")))
		if len(lines)+len(next) > limit-1 && index < len(v.pending)-1 || len(lines)+len(next) > limit {
			return append(lines, v.style.muted.Render(fmt.Sprintf("  %s %d more", v.style.glyphs.pending, len(v.pending)-index)))
		}
		lines = append(lines, next...)
	}
	return lines
}

func (v *View) activeLines() []string {
	active := v.active
	spinner := v.style.accent.Render(v.style.glyphs.spinner[v.frame%len(v.style.glyphs.spinner)])
	name := active.name
	if active.title != "" {
		name = active.title
	}
	detail := active.detail
	line := v.row(spinner, v.style.strong.Render(name), v.style.accent.Render(coarse(v.now().Sub(active.started))))
	if current := active.download; !current.started.IsZero() && current.done > 0 {
		line, detail = v.downloadLines(spinner, name, current)
	}
	lines := []string{line}
	if detail != "" {
		lines = append(lines, v.style.muted.Render(ansi.Truncate("    "+detail, v.width(), "…")))
	}
	return lines
}

func (v *View) downloadLines(spinner, name string, current download) (string, string) {
	elapsed := v.now().Sub(current.started).Seconds()
	rate := 0.0
	if elapsed > 0 {
		rate = float64(current.done) / elapsed
	}
	detail := fmt.Sprintf("%s MB/s", megabytes(rate))
	if current.total <= 0 {
		return v.row(spinner, v.style.strong.Render(name), v.style.muted.Render(megabytes(float64(current.done))+" MB")), detail
	}
	share := min(1, float64(current.done)/float64(current.total))
	filled := int(math.Round(share * barWidth))
	bar := v.style.accent.Render(strings.Repeat(v.style.glyphs.filled, filled)) + v.style.rest.Render(strings.Repeat(v.style.glyphs.empty, barWidth-filled))
	if rate > 0 {
		left := time.Duration(float64(current.total-current.done) / rate * float64(time.Second))
		detail += ", " + coarse(left+time.Second) + " left"
	}
	padding := strings.Repeat(" ", max(1, nameWidth-ansi.StringWidth(name)))
	amount := v.style.muted.Render(fmt.Sprintf("%s / %s MB", megabytes(float64(current.done)), megabytes(float64(current.total))))
	return v.row(spinner, v.style.strong.Render(name)+padding+bar+fmt.Sprintf("  %3d%%", int(share*100)), amount), detail
}

func megabytes(bytes float64) string {
	value := bytes / 1e6
	if value < 10 {
		return fmt.Sprintf("%.1f", value)
	}
	return fmt.Sprintf("%.0f", value)
}

func precise(elapsed time.Duration) string {
	if elapsed < time.Minute {
		return fmt.Sprintf("%.1fs", elapsed.Seconds())
	}
	return coarse(elapsed)
}

func coarse(elapsed time.Duration) string {
	seconds := int(max(0, elapsed).Seconds())
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	return fmt.Sprintf("%dm %02ds", seconds/60, seconds%60)
}
