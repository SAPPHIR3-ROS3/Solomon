package compression

import "strings"

const longestHeadline = 160

func Headline(text string) string {
	last, found, highest := "", "", levelWarning
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(cleanLine(strings.TrimRight(line, "\n")))
		if line == "" {
			continue
		}
		last = line
		if current := classify(line); current > highest {
			found, highest = line, current
		}
	}
	if found == "" {
		found = last
	}
	if len(found) > longestHeadline {
		found = clip(found, longestHeadline) + "..."
	}
	return found
}
