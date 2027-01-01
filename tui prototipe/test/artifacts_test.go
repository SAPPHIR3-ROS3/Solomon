package test

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func insideCard(row string) string {
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(row), "│"), "│")
}

func TestArtifactFramesAreClosed(t *testing.T) {
	strip := regexp.MustCompile("\\x1b\\[[0-9;]*m")
	for _, width := range []string{"42", "80", "120"} {
		out, err := exec.Command("../mission", "--snapshot", width, "200", "tool_call").Output()
		if err != nil {
			t.Fatal(err)
		}
		rows := strings.Split(strip.ReplaceAllString(string(out), ""), "\n")
		for _, title := range []string{"Source", "Result"} {
			top := -1
			for i, row := range rows {
				if strings.Contains(row, title) && strings.Contains(row, "╭") {
					top = i
					break
				}
			}
			if top < 0 {
				t.Fatalf("width %s missing %s frame", width, title)
			}
			right := "╮"
			vertical := "│"
			bottom := "╰"
			bottomRight := "╯"
			header := insideCard(rows[top])
			if !strings.HasSuffix(header, right) {
				t.Errorf("%s: top border is open", title)
			}
			cells := lipgloss.Width(header)
			closed := false
			for _, row := range rows[top+1:] {
				row = insideCard(row)
				if strings.HasPrefix(row, bottom) {
					if !strings.HasSuffix(row, bottomRight) {
						t.Errorf("%s: bottom border is open", title)
					}
					if lipgloss.Width(row) != cells {
						t.Errorf("%s: bottom edge misaligned", title)
					}
					closed = true
					break
				}
				if !strings.HasPrefix(row, vertical) || !strings.HasSuffix(row, vertical) {
					t.Errorf("%s: missing side border in %q", title, row)
				}
				if lipgloss.Width(row) != cells {
					t.Errorf("%s: side edges misaligned", title)
				}
			}
			if !closed {
				t.Errorf("%s: missing bottom edge", title)
			}
		}
	}
}
