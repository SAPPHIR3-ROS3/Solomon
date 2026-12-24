package bm25

import (
	"strings"
	"unicode"
)

func Tokenize(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func TokenizeCode(s string) []string {
	words := strings.FieldsFunc(s, func(r rune) bool {
		return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	var tokens []string
	for _, word := range words {
		parts := splitIdentifier(word)
		if len(parts) > 1 {
			tokens = append(tokens, strings.ToLower(word))
		}
		tokens = append(tokens, parts...)
	}
	return tokens
}

func splitIdentifier(word string) []string {
	var parts []string
	for _, piece := range strings.Split(word, "_") {
		runes := []rune(piece)
		start := 0
		for i := 1; i < len(runes); i++ {
			camel := unicode.IsUpper(runes[i]) && !unicode.IsUpper(runes[i-1])
			acronym := unicode.IsUpper(runes[i-1]) && unicode.IsUpper(runes[i]) && i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if camel || acronym {
				parts = append(parts, strings.ToLower(string(runes[start:i])))
				start = i
			}
		}
		if start < len(runes) {
			parts = append(parts, strings.ToLower(string(runes[start:])))
		}
	}
	return parts
}
