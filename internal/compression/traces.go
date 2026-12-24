package compression

import (
	"regexp"
	"strings"
)

const (
	maxTraces     = 3
	maxTraceLines = 20
	headFrames    = 3
	appFrames     = 5
)

type flavor int

const (
	flavorNone flavor = iota
	flavorPython
	flavorAt
	flavorRust
	flavorGo
)

type trace struct {
	start  int
	end    int
	flavor flavor
}

var (
	goroutinePattern   = regexp.MustCompile(`^goroutine \d+ .*\[`)
	goOpenerPattern    = regexp.MustCompile(`^(?:panic: |fatal error: |goroutine \d+ .*\[)`)
	goCallPattern      = regexp.MustCompile(`^(?:created by |[\w./*()\[\]-]+\.[\w.*()\[\]-]+\(.*\)$)`)
	goLinePattern      = regexp.MustCompile(`^(?:\t|panic: |fatal error: |goroutine \d+ |\[signal |exit status )`)
	pythonFramePattern = regexp.MustCompile(`^\s*File "[^"]+", line \d+`)
	atFramePattern     = regexp.MustCompile(`^\s+at (?:async )?[^\s(]+.*[(:]\S*\d+\)?|^\s+at [\w.$/<>]+\(`)
	atChainPattern     = regexp.MustCompile(`^\s*(?:Caused by:|Suppressed:|--->|--- End of|\.\.\. \d+ more)`)
	rustOpenerPattern  = regexp.MustCompile(`^(?:thread '.*panicked at|stack backtrace:)`)
	rustFramePattern   = regexp.MustCompile(`^\s*\d+: `)
	rustLinePattern    = regexp.MustCompile(`^(?:\s|stack backtrace:|note: |\d+: )`)
	chainPattern       = regexp.MustCompile(`^\s*(?:During handling of the above|The above exception was)`)
	runtimePattern     = regexp.MustCompile(`^\s*(?:at (?:java|jdk|sun|javax|scala|System|Microsoft)\.|(?:created by )?runtime\.|testing\.)|site-packages/|/usr/lib/python|lib/python3\.|node:internal/|node_modules/|\(internal/|core::|std::|alloc::|rust_begin_unwind|__rust_|/rustc/|/go/src/|/libexec/src/`)
)

func chosenTraces(lines []string) []int {
	traces := findTraces(lines)
	seen := map[string]bool{}
	var unique []trace
	for _, found := range traces {
		shape := variablePattern.ReplaceAllString(lines[found.start]+"\n"+lines[min(found.start+1, found.end-1)]+"\n"+lines[found.end-1], "#")
		if !seen[shape] {
			seen[shape] = true
			unique = append(unique, found)
		}
	}
	if len(unique) > maxTraces {
		unique = append(unique[:maxTraces-1], unique[len(unique)-1])
	}
	var result []int
	for _, found := range unique {
		result = append(result, collapse(lines, found)...)
	}
	return result
}

func findTraces(lines []string) []trace {
	var traces []trace
	for i := 0; i < len(lines); {
		kind := opener(lines[i])
		if kind == flavorNone {
			i++
			continue
		}
		end := i + 1
		for end < len(lines) && continues(kind, lines, end) {
			end++
		}
		if kind == flavorPython && end < len(lines) && lines[end] != "" {
			end++
		}
		next := end
		for end > i+1 && lines[end-1] == "" {
			end--
		}
		if end-i > 1 {
			traces = append(traces, trace{i, end, kind})
		}
		i = next
	}
	return traces
}

func opener(line string) flavor {
	switch {
	case strings.HasPrefix(strings.TrimSpace(line), "Traceback (most recent call last)"), pythonFramePattern.MatchString(line):
		return flavorPython
	case atFramePattern.MatchString(line):
		return flavorAt
	case rustOpenerPattern.MatchString(line):
		return flavorRust
	case goOpenerPattern.MatchString(line):
		return flavorGo
	}
	return flavorNone
}

func continues(kind flavor, lines []string, index int) bool {
	line := lines[index]
	if line == "" {
		return true
	}
	switch kind {
	case flavorPython:
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "Traceback") || chainPattern.MatchString(line) {
			return true
		}
		for next := index + 1; next < len(lines); next++ {
			if lines[next] != "" {
				return chainPattern.MatchString(lines[next])
			}
		}
		return false
	case flavorAt:
		return atFramePattern.MatchString(line) || atChainPattern.MatchString(line)
	case flavorRust:
		return rustLinePattern.MatchString(line) || lines[index-1] != "" && strings.HasPrefix(lines[index-1], "thread '")
	}
	return goLinePattern.MatchString(line) || goCallPattern.MatchString(line)
}

func isFrame(kind flavor, line string) bool {
	switch kind {
	case flavorPython:
		return pythonFramePattern.MatchString(line)
	case flavorAt:
		return atFramePattern.MatchString(line)
	case flavorRust:
		return rustFramePattern.MatchString(line)
	}
	return !strings.HasPrefix(line, "\t") && goCallPattern.MatchString(line)
}

func collapse(lines []string, found trace) []int {
	var result []int
	frames, app := 0, 0
	dropping := false
	for i := found.start; i < found.end && len(result) < maxTraceLines-1; i++ {
		line := lines[i]
		if !isFrame(found.flavor, line) {
			indented := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
			if dropping && indented && !atChainPattern.MatchString(line) {
				continue
			}
			dropping = false
			result = append(result, i)
			continue
		}
		frames++
		isRuntime := runtimePattern.MatchString(line) || i+1 < found.end && found.flavor == flavorGo && runtimePattern.MatchString(lines[i+1])
		dropping = frames > headFrames && (isRuntime || app >= appFrames)
		if dropping {
			continue
		}
		if !isRuntime {
			app++
		}
		result = append(result, i)
	}
	if last := found.end - 1; len(result) > 0 && result[len(result)-1] != last {
		result = append(result, last)
	}
	return result
}
