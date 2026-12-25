package tooling

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/filechanges"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
)

func WriteFileChanges(out io.Writer, changes []filechanges.Change) {
	added, removed := 0, 0
	for _, c := range changes {
		added += c.Added
		removed += c.Removed
	}
	fmt.Fprintf(out, "\n%s  %s %s\n", termcolor.WrapSystem(fmt.Sprintf("╭─ %d changed files", len(changes))), termcolor.WrapAssistant(fmt.Sprintf("+%d", added)), termcolor.WrapRed(fmt.Sprintf("-%d", removed)))
	folders := map[string]bool{}
	for _, c := range changes {
		parts := strings.Split(c.Name, "/")
		for i := 1; i < len(parts); i++ {
			folder := strings.Join(parts[:i], "/")
			if !folders[folder] {
				folders[folder] = true
				fmt.Fprintf(out, "%s%s\n", termcolor.WrapThinking("│ "+strings.Repeat("  ", i-1)), termcolor.WrapTool(changeLabel(parts[i-1])+"/"))
			}
		}
		label := changeLabel(parts[len(parts)-1])
		counts := termcolor.WrapAssistant(fmt.Sprintf("+%d", c.Added)) + " " + termcolor.WrapRed(fmt.Sprintf("-%d", c.Removed))
		if c.Binary {
			counts = termcolor.WrapThinking("binary")
		}
		fmt.Fprintf(out, "%s%s  %s\n", termcolor.WrapThinking("│ "+strings.Repeat("  ", len(parts)-1)), termcolor.WrapWhite(label), counts)
	}
	fmt.Fprintln(out, termcolor.WrapSystem("╰─"))
}

func changeLabel(label string) string {
	if strings.ContainsAny(label, "\x1b\r\n\t") {
		return strconv.Quote(label)
	}
	return label
}
