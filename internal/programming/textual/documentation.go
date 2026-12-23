package textual

import "strings"

const (
	maxSignatureLines     = 20
	maxDocumentationLines = 60
)

func Describe(text, language string, declared Declaration) (signature, documentation string) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if declared.Line < 1 || declared.Line > len(lines) {
		return declared.Text, ""
	}
	first := declared.Line - 1
	last := signatureEnd(lines, first)
	if last == first {
		signature = declared.Text
	} else {
		margin := lines[first][:len(lines[first])-len(strings.TrimLeft(lines[first], " \t"))]
		parts := make([]string, 0, last-first+1)
		for _, line := range lines[first : last+1] {
			parts = append(parts, strings.TrimRight(strings.TrimPrefix(line, margin), " \t"))
		}
		signature = strings.Join(parts, "\n")
	}
	if language == "python" {
		signature = strings.TrimSuffix(signature, ":")
		if documentation = docstringAfter(lines, last+1); documentation != "" {
			return signature, documentation
		}
	}
	return strings.TrimRight(strings.TrimSuffix(signature, "{"), " \t"), commentAbove(lines, first, language)
}

func signatureEnd(lines []string, first int) int {
	depth := 0
	for i := first; i < len(lines) && i < first+maxSignatureLines; i++ {
		line := strings.TrimRight(lines[i], " \t")
		depth += strings.Count(line, "(") + strings.Count(line, "[") - strings.Count(line, ")") - strings.Count(line, "]")
		if depth <= 0 {
			return i
		}
	}
	return first
}

func docstringAfter(lines []string, from int) string {
	for ; from < len(lines) && strings.TrimSpace(lines[from]) == ""; from++ {
	}
	if from >= len(lines) {
		return ""
	}
	quotes := docstring(strings.TrimSpace(lines[from]))
	if quotes == "" {
		return ""
	}
	_, line, _ := strings.Cut(lines[from], quotes)
	var found []string
	for {
		content, _, closed := strings.Cut(line, quotes)
		found = append(found, strings.TrimSpace(content))
		from++
		if closed || from >= len(lines) || len(found) == maxDocumentationLines {
			return strings.TrimSpace(strings.Join(found, "\n"))
		}
		line = lines[from]
	}
}

func commentAbove(lines []string, first int, language string) string {
	comments := commented(lines[:first], language)
	at := first - 1
	for ; at >= 0 && !comments[at]; at-- {
		line := strings.TrimSpace(lines[at])
		if !strings.HasPrefix(line, "@") && !strings.HasPrefix(line, "#[") && !strings.HasPrefix(line, "[") && !strings.HasPrefix(line, "template") {
			return ""
		}
	}
	last := at
	for ; at >= 0 && comments[at] && last-at < maxDocumentationLines; at-- {
	}
	var found []string
	prefix := marker(language)
	for _, line := range lines[at+1 : last+1] {
		if language == "go" && strings.HasPrefix(line, "//go:") || strings.HasPrefix(line, "#!") {
			continue
		}
		found = append(found, uncomment(line, prefix))
	}
	return strings.TrimSpace(strings.Join(found, "\n"))
}
