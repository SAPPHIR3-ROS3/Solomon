package compression

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	minLogLines  = 50
	minKeptLines = 10
	maxLogLines  = 100
	maxErrors    = 10
	maxFails     = 40
	maxWarnings  = 5
	maxSummaries = 20
	maxSampled   = 30
	contextLines = 3
	failureLines = 10
	longestLine  = 1000
	shortGap     = 60
)

var variablePattern = regexp.MustCompile(`0x[0-9a-fA-F]+|\b[0-9a-f]{8,}\b|\d+`)

func Logs(text string, query Query) (Result, bool) {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) < minLogLines {
		return Result{}, false
	}
	var failures, errors, warnings, summaries []int
	documents := make([][]string, len(lines))
	for i, line := range lines {
		lines[i] = shorten(cleanLine(line), longestLine)
		documents[i] = []string{lines[i]}
		switch classify(lines[i]) {
		case levelError:
			errors = append(errors, i)
		case levelFail:
			failures = append(failures, i)
		case levelWarning:
			warnings = append(warnings, i)
		}
		if summaryPattern.MatchString(lines[i]) && !passingPattern.MatchString(lines[i]) {
			summaries = append(summaries, i)
		}
	}
	chosen := newSelection(len(lines))
	take := func(indexes ...int) {
		for _, index := range indexes {
			if chosen.count < maxLogLines {
				chosen.add(index)
			}
		}
	}
	take(0, len(lines)-1)
	errors = distinct(errors, lines, maxErrors)
	failures = distinct(failures, lines, maxFails)
	take(errors...)
	take(failures...)
	take(summaries[max(0, len(summaries)-maxSummaries):]...)
	for _, index := range chosenTraces(lines) {
		take(index)
	}
	for _, index := range append(errors, failures[:min(len(failures), maxErrors)]...) {
		take(surroundings(lines, index)...)
	}
	take(distinct(warnings, lines, maxWarnings)...)
	limit := OptimalCount(lines, minKeptLines, maxLogLines)
	chosen.addReferences(lines, query, contextLines)
	ranking := plainRanking()
	variant := chosen.fill(filler{limit: max(limit, chosen.count+minRelevant), sample: min(limit, maxSampled), documents: documents, texts: lines, ranking: ranking, query: query})
	chosen.closeGaps(lines, shortGap)
	if chosen.count == len(lines) {
		return Result{}, false
	}
	kept := chosen.render(lines, func(from, to int) string {
		return fmt.Sprintf("[... %d lines omitted, %d-%d ...]", to-from, from+1, to)
	})
	return Result{Kind: KindLog, Variant: variant, Text: strings.Join(kept, "\n"), Saved: text, Kept: chosen.count, Total: len(lines)}, true
}

func surroundings(lines []string, index int) []int {
	var result []int
	for i := index - contextLines; i <= index+contextLines; i++ {
		if i >= 0 && i < len(lines) && lines[i] != "" && !passingPattern.MatchString(lines[i]) {
			result = append(result, i)
		}
	}
	if !failurePattern.MatchString(lines[index]) {
		return result
	}
	for i := index + contextLines + 1; i < min(len(lines), index+failureLines+1); i++ {
		if !strings.HasPrefix(lines[i], " ") && !strings.HasPrefix(lines[i], "\t") {
			break
		}
		result = append(result, i)
	}
	return result
}

func distinct(indexes []int, lines []string, limit int) []int {
	if len(indexes) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var result []int
	for _, index := range indexes {
		shape := variablePattern.ReplaceAllString(strings.TrimSpace(lines[index]), "#")
		if !seen[shape] {
			seen[shape] = true
			result = append(result, index)
		}
	}
	last := indexes[len(indexes)-1]
	if result[len(result)-1] == last {
		if len(result) > limit {
			return append(result[:limit-1], last)
		}
		return result
	}
	return append(result[:min(len(result), limit-1)], last)
}
