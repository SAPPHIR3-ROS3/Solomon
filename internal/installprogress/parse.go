package installprogress

import (
	"bytes"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const (
	markerEdge = "──"
	tailLimit  = 16
)

func Marker(name string) string {
	return markerEdge + " " + name + " " + markerEdge
}

func (v *View) Write(data []byte) (int, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.partial = append(v.partial, data...)
	for {
		end := bytes.IndexByte(v.partial, '\n')
		if end < 0 {
			return len(data), nil
		}
		line := string(v.partial[:end])
		v.partial = v.partial[end+1:]
		v.line(line)
	}
}

func (v *View) line(raw string) {
	raw = strings.TrimRight(raw, "\r")
	if index := strings.LastIndex(raw, "\r"); index >= 0 {
		raw = raw[index+1:]
	}
	line := strings.TrimSpace(ansi.Strip(strings.ReplaceAll(raw, "\t", "  ")))
	if name, ok := markerName(line); ok {
		v.begin(name)
		return
	}
	if line == "" || v.active == nil || v.closed {
		return
	}
	v.resume()
	active := v.active
	if strings.HasPrefix(line, "make[") && strings.Contains(line, " directory ") {
		return
	}
	if !strings.HasPrefix(line, "$ ") {
		active.tail = append(active.tail, strings.TrimRight(ansi.Strip(raw), " \t"))
	}
	if len(active.tail) > tailLimit {
		active.tail = active.tail[1:]
	}
	line = strings.TrimSpace(strings.TrimPrefix(line, "→"))
	switch {
	case strings.HasSuffix(line, "skipped"):
		active.skipped = skipReason(line)
	case strings.HasPrefix(line, "Waiting for "):
		active.title, active.detail = line, ""
	case strings.HasPrefix(line, "Agent Permissions unchanged:"), strings.HasPrefix(line, "Vault not prepared:"):
		active.warnings = append(active.warnings, line)
	case strings.Contains(line, "requires administrator authorization"):
		v.suspend()
	default:
		active.detail = summarize(line)
	}
}

func markerName(line string) (string, bool) {
	for _, edge := range []string{markerEdge, "--"} {
		if len(line) > 2*len(edge)+2 && strings.HasPrefix(line, edge+" ") && strings.HasSuffix(line, " "+edge) {
			name := strings.TrimSpace(line[len(edge) : len(line)-len(edge)])
			return name, name != ""
		}
	}
	return "", false
}

func skipReason(line string) string {
	reason := strings.TrimRight(strings.TrimSuffix(line, "skipped"), " -—")
	for _, known := range []string{"already installed", "unchanged"} {
		if strings.HasSuffix(reason, known) {
			return known
		}
	}
	if reason == "" {
		return "skipped"
	}
	return reason
}

func summarize(line string) string {
	command, echoed := strings.CutPrefix(line, "$ ")
	words := strings.Fields(command)
	for len(words) > 1 && isAssignment(words[0]) {
		words, echoed = words[1:], true
	}
	if !echoed && len(words) > 0 && words[0] != "go" {
		return line
	}
	for index, word := range words {
		if index > 0 && strings.HasPrefix(word, "-") {
			words = words[:index]
			break
		}
	}
	return strings.Join(words, " ")
}

func isAssignment(word string) bool {
	name, _, found := strings.Cut(word, "=")
	if !found || name == "" {
		return false
	}
	for _, char := range name {
		if char != '_' && (char < 'A' || char > 'Z') && (char < '0' || char > '9') {
			return false
		}
	}
	return true
}
