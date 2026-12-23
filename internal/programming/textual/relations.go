package textual

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

type Usage struct {
	Occurrence
	Kind string
}

type Caller struct {
	Declaration
	Lines []int
}

const maxHeaderLines = 8

var (
	call     = regexp.MustCompile(`^!?\s*(?:::)?(?:<[^()]*>|\[[^()]*\])?\s*\(`)
	label    = regexp.MustCompile(`^\w+:$`)
	parents  = regexp.MustCompile(`\b(?:extends|implements|with)\b`)
	provided = regexp.MustCompile(`^\s*(?:unsafe\s+)?impl\b(?:\s*<.*?>)?\s+(.+?)\s+for\s+&?(?:mut\s+)?(?:[\w]+::)*` + name)
)

var (
	parenthesized = []string{"go", "python", "javascript", "javascriptreact", "typescript", "typescriptreact", "vue", "svelte", "astro", "rust", "php", "c", "cpp", "objective-c", "objective-cpp", "cuda-cpp", "csharp", "java", "dart", "zig"}
	keyworded     = []string{"java", "groovy", "scala", "dart", "php", "javascript", "javascriptreact", "typescript", "typescriptreact", "vue", "svelte", "astro", "glimmer-js", "glimmer-ts"}
	coloned       = []string{"csharp", "kotlin", "swift", "c", "cpp", "objective-c", "objective-cpp", "cuda-cpp"}
)

func Usages(text, language, word string) []Usage {
	occurrences := Occurrences(text, word)
	if len(occurrences) == 0 {
		return nil
	}
	comments := commented(strings.Split(text, "\n"), language)
	declared := declaredAt(text, language, word)
	found := make([]Usage, 0, len(occurrences))
	for _, occurrence := range occurrences {
		usage := Usage{occurrence, "code"}
		if comments[occurrence.Line-1] {
			usage.Kind = "comment"
		} else if declared[[2]int{occurrence.Line, occurrence.Column}] {
			usage.Kind = "declaration"
		}
		found = append(found, usage)
	}
	return found
}

func declaredAt(text, language, word string) map[[2]int]bool {
	places := map[[2]int]bool{}
	for _, declared := range Declarations(text, language) {
		if declared.Name == word {
			places[[2]int{declared.Line, declared.Column}] = true
		}
	}
	return places
}

func (d Declaration) Callable() bool {
	return d.Kind == "function" || d.Kind == "method" || (d.Kind == "constant" || d.Kind == "variable") && (strings.Contains(d.Text, "=>") || strings.Contains(d.Text, "function"))
}

func Callers(text, language, word string) []Caller {
	usages := Usages(text, language, word)
	if len(usages) == 0 {
		return nil
	}
	lines := strings.Split(text, "\n")
	comments := commented(lines, language)
	functions := map[int]Declaration{}
	for _, declared := range Declarations(text, language) {
		if !declared.Local && declared.Callable() {
			functions[declared.Line] = declared
		}
	}
	var callers []Caller
	for _, usage := range usages {
		rest := after(lines[usage.Line-1], usage.Column, word)
		if usage.Kind != "code" || slices.Contains(parenthesized, language) && !call.MatchString(rest) {
			continue
		}
		caller, inside := enclosing(lines, comments, functions, language, usage.Occurrence)
		if !inside {
			callers = append(callers, Caller{Declaration{Occurrence: usage.Occurrence}, []int{usage.Line}})
			continue
		}
		index := slices.IndexFunc(callers, func(known Caller) bool { return known.Name != "" && known.Line == caller.Line })
		if index < 0 {
			callers = append(callers, Caller{caller, []int{usage.Line}})
		} else if !slices.Contains(callers[index].Lines, usage.Line) {
			callers[index].Lines = append(callers[index].Lines, usage.Line)
		}
	}
	return callers
}

func after(line string, column int, word string) string {
	for range column - 1 {
		_, size := utf8.DecodeRuneInString(line)
		line = line[size:]
	}
	return line[len(word):]
}

func indentation(line string) int {
	width := 0
	for _, r := range line {
		switch r {
		case ' ':
			width++
		case '\t':
			width += 8
		default:
			return width
		}
	}
	return width
}

func enclosing(lines []string, comments []bool, functions map[int]Declaration, language string, usage Occurrence) (Declaration, bool) {
	if declared, ok := functions[usage.Line]; ok && declared.Column < usage.Column {
		return declared, true
	}
	limit := indentation(lines[usage.Line-1])
	braces := marker(language) == "//"
	for i := usage.Line - 2; i >= 0 && limit > 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" || comments[i] || indentation(lines[i]) >= limit || strings.ContainsRune(")]}{", rune(line[0])) {
			continue
		}
		if braces && (label.MatchString(line) || Related(language, "cpp") && line[0] == '#') {
			continue
		}
		if declared, ok := functions[i+1]; ok {
			return declared, true
		}
		limit = indentation(lines[i])
	}
	return Declaration{}, false
}

func CallAt(line string, column int) string {
	runes := []rune(line)
	depth := 0
	for at := min(column-1, len(runes)) - 1; at >= 0; at-- {
		switch runes[at] {
		case ')':
			depth++
		case '(':
			if depth == 0 {
				return WordAt(line, at+1)
			}
			depth--
		}
	}
	return ""
}

func Inherits(language string) bool {
	return language == "python" || language == "ruby" || language == "crystal" || language == "rust" || slices.Contains(keyworded, language) || slices.Contains(coloned, language)
}

func Implementations(text, language, word string) []Declaration {
	if !Inherits(language) || !strings.Contains(text, word) {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var found []Declaration
	if language == "rust" {
		for i, line := range lines {
			match := provided.FindStringSubmatchIndex(line)
			if match == nil || Word(outside(capture(line, match, 1), '<', '>')) != word {
				continue
			}
			found = append(found, Declaration{
				Occurrence: Occurrence{Line: i + 1, Column: utf8.RuneCountInString(line[:match[4]]) + 1, Text: excerpt(line)},
				Name:       capture(line, match, 2), Kind: "implementation",
			})
		}
		return found
	}
	for _, declared := range Declarations(text, language) {
		if slices.Contains([]string{"class", "interface", "struct", "enum"}, declared.Kind) && len(Occurrences(bases(lines, language, declared), word)) > 0 {
			found = append(found, declared)
		}
	}
	return found
}

func bases(lines []string, language string, declared Declaration) string {
	first := declared.Line - 1
	header := after(lines[first], declared.Column, declared.Name)
	if language == "ruby" || language == "crystal" {
		header, _, _ = strings.Cut(header, "#")
		_, parent, _ := strings.Cut(header, "<")
		return parent
	}
	for i := first + 1; i < len(lines) && i < first+maxHeaderLines && !strings.ContainsAny(header, "{;"); i++ {
		if language == "python" && strings.Count(header, "(") <= strings.Count(header, ")") {
			break
		}
		if strings.TrimSpace(lines[i]) == "" || types.MatchString(lines[i]) || functions.MatchString(lines[i]) {
			break
		}
		header += " " + lines[i]
	}
	if at := strings.IndexAny(header, "{;"); at >= 0 {
		header = header[:at]
	}
	if language == "python" {
		_, header, _ = strings.Cut(header, "(")
		if at := strings.LastIndex(header, ")"); at >= 0 {
			header = header[:at]
		}
		parts := strings.Split(outside(header, '[', ']'), ",")
		return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return strings.Contains(part, "=") }), ",")
	}
	header = outside(outside(header, '<', '>'), '(', ')')
	if slices.Contains(coloned, language) {
		_, header, _ = strings.Cut(strings.ReplaceAll(header, "::", "."), ":")
		header, _, _ = strings.Cut(header, " where ")
		return header
	}
	at := parents.FindStringIndex(header)
	if at == nil {
		return ""
	}
	return header[at[1]:]
}

func outside(text string, open, close rune) string {
	var kept strings.Builder
	depth := 0
	for _, r := range text {
		switch {
		case r == open:
			depth++
		case r == close:
			depth = max(depth-1, 0)
		case depth == 0:
			kept.WriteRune(r)
		}
	}
	return kept.String()
}
