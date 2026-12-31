package memory

import (
	"regexp"
	"strings"
	"unicode"
)

const randomLength = 32

var (
	secretShapes = regexp.MustCompile("(?i:-----BEGIN [A-Z ]*PRIVATE KEY)" +
		"|\\b(?:sk|pk|rk)[-_][A-Za-z0-9_-]{16,}" +
		"|\\b(?:gh[pousr]_|github_pat_|glpat-|hf_|npm_|xox[abeoprs]-)[A-Za-z0-9_-]{10,}" +
		"|\\b(?:AKIA|ASIA)[A-Z0-9]{16}\\b" +
		"|\\bAIza[A-Za-z0-9_-]{30,}" +
		"|\\beyJ[A-Za-z0-9_-]{8,}\\.[A-Za-z0-9_-]{8,}\\." +
		"|(?i:\\bbearer\\s+[a-z0-9._~+/-]{16,})" +
		"|[a-zA-Z][a-zA-Z0-9+.-]*://[^\\s/:@]+:[^\\s/@]+@")
	secretNames = regexp.MustCompile("(?i)\\b(?:password|passwd|passphrase|pwd|pin|token|secret|segreto|api[ _-]?key|chiave api)\\b[^\\s:=]{0,2}(?:\\s+[\\p{L}\\d._-]+){0,3}?\\s*(?::|=|->|\\bis\\b|è|e')\\s*[\"'`]?([^\\s\"'`]{4,})")
	randomWords = regexp.MustCompile("[A-Za-z0-9+_=-]{32,}")
)

func HasSecret(text string) bool {
	if secretShapes.MatchString(text) {
		return true
	}
	for _, match := range secretNames.FindAllStringSubmatch(text, -1) {
		if strings.ContainsFunc(match[1], unicode.IsDigit) {
			return true
		}
	}
	for _, word := range randomWords.FindAllString(text, -1) {
		if len(word) >= randomLength && strings.ContainsFunc(word, unicode.IsDigit) && strings.ContainsFunc(word, unicode.IsLower) && strings.ContainsFunc(word, unicode.IsUpper) {
			return true
		}
	}
	return false
}
