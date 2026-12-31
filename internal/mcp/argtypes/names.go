package argtypes

import (
	"go/token"
	"strconv"
	"strings"
	"unicode"
)

func functionName(value string) string {
	name := asciiWords(value)
	if name == "" {
		return "tool"
	}
	if name[0] >= '0' && name[0] <= '9' || token.IsKeyword(name) {
		return "_" + name
	}
	return name
}

func snakeName(value string) string {
	if name := asciiWords(value); name != "" {
		return name
	}
	return "value"
}

func asciiWords(value string) string {
	return strings.Trim(strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return r
		}
		return '_'
	}, strings.TrimSpace(value)), "_")
}

func uniqueFieldName(name string, used map[string]bool) string {
	var out strings.Builder
	for word := range strings.SplitSeq(asciiWords(name), "_") {
		if word != "" {
			out.WriteString(strings.ToUpper(word[:1]) + word[1:])
		}
	}
	field := out.String()
	if field == "" || field[0] < 'A' || field[0] > 'Z' {
		field = "Field" + field
	}
	return unique(field, used)
}

func unique(name string, used map[string]bool) string {
	candidate := name
	for i := 2; used[candidate]; i++ {
		candidate = name + strconv.Itoa(i)
	}
	used[candidate] = true
	return candidate
}
