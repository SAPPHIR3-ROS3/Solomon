package compression

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	minMatches     = 10
	maxMatches     = 100
	maxFileMatches = 10
	longestMatch   = 500
)

var (
	matchPattern = regexp.MustCompile(`^((?:[A-Za-z]:[\\/])?[^:]+):(\d+):(.*)$`)
	pathPattern  = regexp.MustCompile(`^\S*[/\\.]\S*$|^[A-Za-z][\w-]*$|[/\\].*\.\w+$`)
	datePattern  = regexp.MustCompile(`^\W?\d{4}[-/]\d\d`)
)

type match struct {
	file   int
	number int
	text   string
}

type matchedFile struct {
	path    string
	matches []int
}

func Matches(text string, query Query) (Result, bool) {
	files, matches, rest := parseMatches(text)
	if len(matches) < minMatches || len(rest)*4 > len(matches) {
		return Result{}, false
	}
	groups := make([]int, len(matches))
	texts := make([]string, len(matches))
	documents := make([][]string, len(matches))
	whole := true
	for i, found := range matches {
		whole = whole && len(found.text) <= longestMatch
		groups[i] = found.file
		texts[i] = found.text
		documents[i] = []string{files[found.file].path, found.text}
	}
	chosen := newGroupedSelection(groups, maxFileMatches)
	limit := min(maxMatches, len(matches))
	chosen.addReferences(texts, query, maxFileMatches)
	variant := chosen.fill(filler{limit: limit, sample: limit, documents: documents, texts: texts, ranking: fieldRanking(1, 1), query: query})
	var lines []string
	for _, file := range files {
		lines = append(lines, renderFile(file, matches, chosen.keep)...)
	}
	lines = append(lines, rest...)
	return Result{Kind: KindSearch, Variant: variant, Text: strings.Join(lines, "\n"), Saved: text, Kept: chosen.count, Total: len(matches), Whole: whole && chosen.count == len(matches)}, true
}

func parseMatches(text string) ([]matchedFile, []match, []string) {
	var files []matchedFile
	var matches []match
	var rest []string
	indexes := map[string]int{}
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" || line == "--" {
			continue
		}
		parts := matchPattern.FindStringSubmatch(line)
		if parts == nil || !pathPattern.MatchString(parts[1]) || datePattern.MatchString(parts[1]) {
			rest = append(rest, line)
			continue
		}
		number, err := strconv.Atoi(parts[2])
		if err != nil {
			rest = append(rest, line)
			continue
		}
		file, ok := indexes[parts[1]]
		if !ok {
			file = len(files)
			indexes[parts[1]] = file
			files = append(files, matchedFile{path: parts[1]})
		}
		files[file].matches = append(files[file].matches, len(matches))
		matches = append(matches, match{file: file, number: number, text: strings.TrimRight(parts[3], " \t")})
	}
	return files, matches, rest
}

func renderFile(file matchedFile, matches []match, keep []bool) []string {
	var shown []string
	var others []int
	for _, index := range file.matches {
		found := matches[index]
		if keep[index] {
			shown = append(shown, fmt.Sprintf("%d:%s", found.number, shorten(found.text, longestMatch)))
		} else {
			others = append(others, found.number)
		}
	}
	if len(shown) == 0 {
		return []string{file.path + ": lines " + ranges(others)}
	}
	if len(shown) == 1 && len(others) == 0 {
		return []string{file.path + ":" + shown[0]}
	}
	lines := append([]string{file.path + ":"}, shown...)
	if len(others) > 0 {
		lines = append(lines, "also lines "+ranges(others))
	}
	return lines
}

func ranges(numbers []int) string {
	slices.Sort(numbers)
	numbers = slices.Compact(numbers)
	var parts []string
	for i := 0; i < len(numbers); {
		from := i
		for i+1 < len(numbers) && numbers[i+1] == numbers[i]+1 {
			i++
		}
		if from == i {
			parts = append(parts, strconv.Itoa(numbers[i]))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", numbers[from], numbers[i]))
		}
		i++
	}
	return strings.Join(parts, ", ")
}
