package textual

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

type Declaration struct {
	Occurrence
	Name      string
	Kind      string
	Container string
	Local     bool
}

const name = `([\p{L}_$][\p{L}\p{N}_$]*)`

const modifiers = `^\s*(?:(?:export|default|declare|public|private|protected|internal|fileprivate|static|final|abstract|async|pub(?:\([^)]*\))?|unsafe|extern(?:\s+"[^"]*")?|const|constexpr|open|override|sealed|non-sealed|partial|data|inline|virtual|readonly|suspend|local|lazy|implicit|external|mutating|nonmutating|typedef|case|value|template\s*<[^>]*>|@\w+(?:\([^)]*\))?)\s+)*`

var (
	functions   = regexp.MustCompile(modifiers + `(?:func|function\s*\*?|fn|def|defp|defmacro|fun|sub|proc|procedure|macro_rules!|macro)\s+(?:\(([^)]*)\)\s*|<[^>]*>\s*)?(?:[\w<>]+(?:\.|::?))*` + name)
	types       = regexp.MustCompile(modifiers + `(class|struct|record|interface|trait|protocol|enum(?:\s+(?:class|struct))?|union|type|typealias|namespace|module|defmodule|mod|object|actor)\s+` + name + `(.*)$`)
	variables   = regexp.MustCompile(modifiers + `(const|let|var|val|static)\s+(?:mut\s+)?` + name + `(.*)$`)
	macros      = regexp.MustCompile(`^\s*#\s*define\s+` + name)
	typed       = regexp.MustCompile(`^(\s*)((?:[\p{L}\p{N}_:<>,\[\]*&?.@]+\s+)+)[*&]*(?:[\w<>]+::)*~?` + name + `\s*\(`)
	methods     = regexp.MustCompile(`^\s+(?:(?:async|static|get|set|public|private|protected|readonly|override)\s+)*\*?#?` + name + `\s*(?:<[^>]*>)?\(.*\)\s*(?::.+)?\{\s*$`)
	commands    = regexp.MustCompile(`^\s*` + name + `\s*\(\)\s*(?:\{.*)?$`)
	assignments = regexp.MustCompile(`^\s*(?:export\s+|local\s+)?` + name + `\s*(?::[^=()]+)?=(?:[^=~]|$)`)
	short       = regexp.MustCompile(`^\s*(?:(?:if|for|switch)\s+)?` + name + `(?:\s*,\s*[\p{L}\p{N}_]+)*\s*:=`)
	group       = regexp.MustCompile(`^(const|var|type)\s*\(\s*$`)
	member      = regexp.MustCompile(`^\t` + name + `\b(.*)$`)
	generics    = regexp.MustCompile(`^\s*(?:\[[^\]]*\])?\s*`)
	inherits    = regexp.MustCompile(`^[^;=()]*(?:$|\{)`)
)

var (
	markup     = []string{"markdown", "plaintext", "json", "jsonc", "yaml", "toml", "html", "xml", "latex", "bibtex", "css", "scss", "less", "sass"}
	statically = []string{"c", "cpp", "objective-c", "objective-cpp", "cuda-cpp", "csharp", "java", "dart"}
	scripts    = []string{"python", "ruby", "julia", "lua", "luau", "r", "shellscript", "elixir"}
	reserved   = []string{"if", "for", "while", "switch", "catch", "return", "else", "new", "throw", "await", "yield", "delete", "goto", "case", "do", "in", "is", "not", "and", "or", "sizeof", "defined", "using", "import", "package", "assert", "co_return", "co_await", "co_yield", "function", "with", "elif", "unless", "until", "when"}
)

func Outlines(language string) bool { return !slices.Contains(markup, language) }

func Declarations(text, language string) []Declaration {
	if !Outlines(language) {
		return nil
	}
	var found []Declaration
	block, number := "", 0
	for line := range strings.SplitSeq(text, "\n") {
		number++
		line = strings.TrimSuffix(line, "\r")
		if comment(line) {
			continue
		}
		if language == "go" {
			if opened := group.FindStringSubmatch(line); opened != nil {
				block = opened[1]
				continue
			}
			if strings.HasPrefix(line, ")") {
				block = ""
			}
		}
		declared, at := declaration(line, language, block)
		if declared.Name == "" {
			continue
		}
		declared.Occurrence = Occurrence{Line: number, Column: utf8.RuneCountInString(line[:at]) + 1, Text: excerpt(line)}
		found = append(found, declared)
	}
	return found
}

func comment(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") && !macros.MatchString(line) {
		return true
	}
	for _, prefix := range []string{"//", "/*", "*", "--", ";"} {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

func capture(line string, match []int, index int) string {
	if match[2*index] < 0 {
		return ""
	}
	return line[match[2*index]:match[2*index+1]]
}

func declaration(line, language, block string) (Declaration, int) {
	indented := line[0] == ' ' || line[0] == '\t'
	clike := slices.Contains(statically, language)
	if block != "" {
		match := member.FindStringSubmatchIndex(line)
		if match == nil {
			return Declaration{}, 0
		}
		return Declaration{Name: capture(line, match, 1), Kind: kind(block, capture(line, match, 2))}, match[2]
	}
	if match := macros.FindStringSubmatchIndex(line); match != nil {
		return Declaration{Name: capture(line, match, 1), Kind: "constant"}, match[2]
	}
	if match := functions.FindStringSubmatchIndex(line); match != nil {
		rest := line[match[1]:]
		if language != "python" || strings.HasPrefix(strings.TrimSpace(rest), "(") || strings.HasPrefix(rest, "[") {
			declared := Declaration{Name: capture(line, match, 2), Kind: "function"}
			if receiver := Word(strings.SplitN(capture(line, match, 1), "[", 2)[0]); receiver != "" {
				declared.Kind, declared.Container = "method", receiver
			}
			return declared, match[4]
		}
	}
	if match := types.FindStringSubmatchIndex(line); match != nil {
		rest := capture(line, match, 3)
		valid := !clike || strings.HasPrefix(capture(line, match, 1), "record") || inherits.MatchString(rest)
		if language == "python" {
			valid = strings.ContainsAny(rest, ":(=")
		}
		if valid {
			return Declaration{Name: capture(line, match, 2), Kind: kind(capture(line, match, 1), rest)}, match[4]
		}
	}
	if clike {
		return signature(line, language)
	}
	if match := variables.FindStringSubmatchIndex(line); match != nil {
		return Declaration{Name: capture(line, match, 2), Kind: kind(capture(line, match, 1), ""), Local: indented}, match[4]
	}
	if Related(language, "typescript") {
		if match := methods.FindStringSubmatchIndex(line); match != nil && !slices.Contains(reserved, capture(line, match, 1)) {
			return Declaration{Name: capture(line, match, 1), Kind: "method"}, match[2]
		}
	}
	if language == "shellscript" {
		if match := commands.FindStringSubmatchIndex(line); match != nil {
			return Declaration{Name: capture(line, match, 1), Kind: "function"}, match[2]
		}
	}
	pattern := short
	if slices.Contains(scripts, language) {
		pattern = assignments
	} else if language != "go" {
		return Declaration{}, 0
	}
	if match := pattern.FindStringSubmatchIndex(line); match != nil {
		return Declaration{Name: capture(line, match, 1), Kind: "variable", Local: indented}, match[2]
	}
	return Declaration{}, 0
}

func signature(line, language string) (Declaration, int) {
	match := typed.FindStringSubmatchIndex(line)
	if match == nil {
		return Declaration{}, 0
	}
	declared := capture(line, match, 3)
	words := strings.Fields(capture(line, match, 2))
	if slices.Contains(reserved, declared) || slices.ContainsFunc(words, func(word string) bool { return slices.Contains(reserved, word) }) {
		return Declaration{}, 0
	}
	if strings.HasSuffix(strings.TrimSpace(line), ";") && capture(line, match, 1) != "" && Related(language, "cpp") {
		return Declaration{}, 0
	}
	return Declaration{Name: declared, Kind: "function"}, match[6]
}

func kind(keyword, rest string) string {
	keyword, _, _ = strings.Cut(keyword, " ")
	switch keyword {
	case "type":
		for _, form := range []string{"struct", "interface"} {
			if strings.HasPrefix(generics.ReplaceAllString(rest, ""), form) {
				return form
			}
		}
		return "type"
	case "trait", "protocol":
		return "interface"
	case "record", "union":
		return "struct"
	case "object", "actor":
		return "class"
	case "typealias":
		return "type"
	case "mod", "defmodule":
		return "module"
	case "const":
		return "constant"
	case "let", "var", "val", "static":
		return "variable"
	}
	return keyword
}
