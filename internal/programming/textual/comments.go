package textual

import (
	"slices"
	"strings"
)

var markers = map[string][]string{
	"--": {"lua", "luau", "haskell", "elm", "purescript", "sql", "ada", "vhdl"},
	"#":  {"python", "ruby", "shellscript", "perl", "r", "julia", "elixir", "crystal", "nim", "nix", "fish", "nushell", "awk", "cmake", "dockerfile", "dockercompose", "yaml", "toml", "graphql", "just", "puppet", "mojo", "hy"},
	";":  {"common-lisp", "clojure", "racket", "fennel", "asm"},
	"%":  {"erlang", "prolog", "latex", "tex", "bibtex"},
}

func marker(language string) string {
	for prefix, languages := range markers {
		if slices.Contains(languages, language) {
			return prefix
		}
	}
	return "//"
}

func docstring(line string) string {
	line = strings.TrimLeft(line, "rRuU")
	for _, quotes := range []string{`"""`, `'''`} {
		if strings.HasPrefix(line, quotes) {
			return quotes
		}
	}
	return ""
}

func unclosed(line string) string {
	for _, quotes := range []string{`"""`, `'''`} {
		if strings.Count(line, quotes)%2 == 1 {
			return quotes
		}
	}
	return ""
}

func commented(lines []string, language string) []bool {
	prefix := marker(language)
	result := make([]bool, len(lines))
	closing, text := "", false
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if closing != "" {
			result[i] = !text
			if strings.Contains(line, closing) {
				closing, text = "", false
			}
			continue
		}
		opening := ""
		switch {
		case strings.HasPrefix(line, prefix):
			result[i] = true
		case prefix == "//" && strings.HasPrefix(line, "/*"):
			opening, closing = "/*", "*/"
		case language == "python":
			opening = docstring(line)
			closing = opening
			if opening == "" {
				closing = unclosed(line)
				text = closing != ""
			}
		}
		if opening == "" {
			continue
		}
		_, rest, _ := strings.Cut(line, opening)
		_, code, closed := strings.Cut(rest, closing)
		result[i] = !closed || strings.TrimSpace(code) == ""
		if closed {
			closing = ""
		}
	}
	return result
}

func uncomment(line, prefix string) string {
	line = strings.TrimSpace(line)
	if prefix == "//" {
		line = strings.TrimSuffix(line, "*/")
		for _, opening := range []string{"/**", "/*!", "/*", "*", "///", "//!", "//"} {
			if rest, found := strings.CutPrefix(line, opening); found {
				line = rest
				break
			}
		}
	} else {
		line = strings.TrimLeft(line, prefix)
	}
	return strings.TrimRight(strings.TrimPrefix(line, " "), " \t")
}
