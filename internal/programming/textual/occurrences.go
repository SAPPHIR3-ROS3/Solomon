package textual

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const Source = "text search"

type Occurrence struct {
	Line   int
	Column int
	Text   string
}

func identifier(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func Word(symbol string) string {
	parts := strings.FieldsFunc(symbol, func(r rune) bool { return !identifier(r) })
	if len(parts) == 0 {
		return ""
	}
	return parts[len(parts)-1]
}

func WordAt(line string, column int) string {
	runes := []rune(line)
	at := column - 1
	if at < 0 || at > len(runes) {
		return ""
	}
	if at == len(runes) || !identifier(runes[at]) {
		at--
	}
	if at < 0 || !identifier(runes[at]) {
		return ""
	}
	start, end := at, at
	for start > 0 && identifier(runes[start-1]) {
		start--
	}
	for end < len(runes) && identifier(runes[end]) {
		end++
	}
	return string(runes[start:end])
}

func Occurrences(text, word string) []Occurrence {
	var found []Occurrence
	if word == "" || !strings.Contains(text, word) {
		return nil
	}
	number := 0
	for line := range strings.SplitSeq(text, "\n") {
		number++
		for from := 0; ; {
			index := strings.Index(line[from:], word)
			if index < 0 {
				break
			}
			index += from
			from = index + len(word)
			before, _ := utf8.DecodeLastRuneInString(line[:index])
			after, _ := utf8.DecodeRuneInString(line[from:])
			if index > 0 && identifier(before) || from < len(line) && identifier(after) {
				continue
			}
			found = append(found, Occurrence{Line: number, Column: utf8.RuneCountInString(line[:index]) + 1, Text: excerpt(line)})
		}
	}
	return found
}

func excerpt(line string) string {
	line = strings.TrimSpace(line)
	if runes := []rune(line); len(runes) > 240 {
		return string(runes[:240]) + "…"
	}
	return line
}

var families = [][]string{
	{"c", "cpp", "objective-c", "objective-cpp", "cuda-cpp"},
	{"javascript", "javascriptreact", "typescript", "typescriptreact", "vue", "svelte", "astro", "glimmer-js", "glimmer-ts"},
	{"java", "kotlin", "scala", "groovy"},
}

func Related(a, b string) bool {
	return a == b || slices.ContainsFunc(families, func(family []string) bool {
		return slices.Contains(family, a) && slices.Contains(family, b)
	})
}
