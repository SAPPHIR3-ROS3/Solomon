package filedigest

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const maxPartLines = 150

var lineNumber = regexp.MustCompile(`^\s*\d+  ?`)

type part struct {
	start, end int
}

func (p part) String() string {
	if p.start == p.end {
		return fmt.Sprint(p.start)
	}
	return fmt.Sprintf("%d-%d", p.start, p.end)
}

func (p part) copy(lines []string) string {
	var text []string
	for number := p.start; number <= p.end; number++ {
		text = append(text, strings.TrimRight(fmt.Sprintf("%d  %s", number, lines[number-1]), " \t\r"))
	}
	return strings.Join(text, "\n")
}

func splitLines(content string) []string {
	if content == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(content, "\n"), "\n")
}

func locate(lines []string, wanted quote) (part, bool) {
	starts := matches(lines, wanted.from)
	if len(starts) != 1 {
		return part{}, false
	}
	start := starts[0]
	end := start
	if ends := matches(lines[start:], wanted.to); len(ends) > 0 {
		end = start + ends[0]
	}
	return part{start + 1, min(end+1, start+maxPartLines)}, true
}

func matches(lines []string, wanted string) []int {
	if strings.TrimSpace(wanted) == "" {
		return nil
	}
	right := func(text string) string { return strings.TrimRight(text, " \t\r") }
	for _, attempt := range []struct {
		wanted string
		clean  func(string) string
	}{
		{wanted, right},
		{wanted, strings.TrimSpace},
		{lineNumber.ReplaceAllString(wanted, ""), right},
		{lineNumber.ReplaceAllString(wanted, ""), strings.TrimSpace},
	} {
		text := attempt.clean(attempt.wanted)
		if text == "" {
			continue
		}
		var found []int
		for index, line := range lines {
			if attempt.clean(line) == text {
				found = append(found, index)
			}
		}
		if len(found) > 0 {
			return found
		}
	}
	return nil
}

func join(parts []part) []part {
	slices.SortFunc(parts, func(a, b part) int { return cmp.Or(a.start-b.start, a.end-b.end) })
	var joined []part
	for _, next := range parts {
		if last := len(joined) - 1; last >= 0 && next.start <= joined[last].end+1 {
			joined[last].end = max(joined[last].end, next.end)
			continue
		}
		joined = append(joined, next)
	}
	return joined
}
