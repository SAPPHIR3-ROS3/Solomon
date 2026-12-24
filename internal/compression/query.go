package compression

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/bm25"
)

const maxQueryPart = 4000

var referencePattern = regexp.MustCompile(`[\p{L}\p{N}_][\p{L}\p{N}_./\\:-]*[\p{L}\p{N}_]`)

type Query struct {
	Message   string
	Intent    string
	Arguments string
}

func (q Query) terms() []string {
	seen := map[string]bool{}
	var terms []string
	for _, part := range []string{q.Message, q.Intent, q.Arguments} {
		for _, term := range bm25.TokenizeCode(clip(part, maxQueryPart)) {
			if utf8.RuneCountInString(term) > 1 && !seen[term] {
				seen[term] = true
				terms = append(terms, term)
			}
		}
	}
	return terms
}

func (q Query) references() []string {
	seen := map[string]bool{}
	var references []string
	for _, word := range referencePattern.FindAllString(clip(q.Message, maxQueryPart), -1) {
		if !seen[word] && isReference(word) {
			seen[word] = true
			references = append(references, word)
		}
	}
	return references
}

func clip(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return strings.ToValidUTF8(text[:limit], "")
}

func isReference(word string) bool {
	if utf8.RuneCountInString(word) < 3 {
		return false
	}
	if strings.ContainsAny(word, "_/\\.") || strings.ContainsFunc(word, unicode.IsDigit) {
		return true
	}
	previous := rune(0)
	for _, r := range word {
		if unicode.IsLower(previous) && unicode.IsUpper(r) {
			return true
		}
		previous = r
	}
	return false
}

func mentions(text, reference string) bool {
	for start := 0; ; {
		index := strings.Index(text[start:], reference)
		if index < 0 {
			return false
		}
		begin := start + index
		end := begin + len(reference)
		before, _ := utf8.DecodeLastRuneInString(text[:begin])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if (begin == 0 || !isWordRune(before)) && (end == len(text) || !isWordRune(after)) {
			return true
		}
		start = end
	}
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}
