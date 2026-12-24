package compression

import (
	"regexp"
	"strings"
)

type level int

const (
	levelNone level = iota
	levelWarning
	levelFail
	levelError
)

var (
	ansiPattern    = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)
	levelPattern   = regexp.MustCompile(`(?i:\b(errors?|fatal|critical|panic|failed|failures?|fail|warnings?|warn)\b)|\b[A-Z]\w*(?:Error|Exception)\b|^E {3,}\S|^\s*not ok\b|^\s*[✗✖×] `)
	zeroPattern    = regexp.MustCompile(`^\s*[:=]?\s*0\b`)
	passingPattern = regexp.MustCompile(`^\s*(?:ok\s+\S|=== (?:RUN|PAUSE|CONT|NAME)\b|--- (?:PASS|SKIP)\b)|\bPASSED\b|\.\.\. ok$|^\s*ok \d+\b|^\s*# Subtest: |^\s*[✓✔√] `)
	failurePattern = regexp.MustCompile(`^\s*(?:--- FAIL|not ok \d+)\b`)
	summaryPattern = regexp.MustCompile(`^(?:={3,}|-{3,}) .*\w|^(?:PASS|FAIL)$|^\d+ (?:passed|failed|skipped|errors?|warnings?)\b|^(?:Tests?|Suites?|Test Suites):?\s+\d|^(?:TOTAL|Total|Summary|SUMMARY)\b|^(?:Build|BUILD|Compile|Test)\b.*(?i:succeeded|successful|failed|complete)|^test result:|^\s*Finished |^exit status |^Ran \d+ tests?|^# (?:tests|pass|fail|skipped|cancelled) \d+$`)
	logPattern     = regexp.MustCompile(`^\[?\d{4}[-/]\d\d[-/]\d\d[T ]\d\d:\d\d|^\[?\d\d:\d\d:\d\d|^[A-Z][a-z]{2} [ \d]\d \d\d:\d\d:\d\d |^\W{0,2}(?:TRACE|DEBUG|INFO|NOTICE|WARN|WARNING|ERROR|FATAL|CRITICAL)\b|\b(?:level|lvl)=\w+|\[(?i:trace|debug|info|warn|warning|error)\]`)
	runnerPattern  = regexp.MustCompile(`^\s*(?:=== RUN|--- (?:FAIL|PASS|SKIP): )|^(?:ok  \t|FAIL\t|\?   \t)|^={3,} .+ ={3,}$|^\S+::\S+ (?:PASSED|FAILED|ERROR|SKIPPED)|^(?:FAILED|ERROR) \S+::|^npm (?:ERR!|error|WARN|warn) |^\s*(?:Compiling|Downloaded|Downloading|Checking) \S+ v\d|^test \S+ \.\.\. |^TAP version \d|^\s*(?:not )?ok \d+ |^\s*[✓✔√✗✖×] |^make(?:\[\d+\])?: |^(?:PASS|FAIL) \S+\.\w+|^Test Suites:|^\[(?:INFO|ERROR|WARNING)\]|^#\d+ (?:\[|\d+\.\d+|DONE|CACHED)`)
	sourcePattern  = regexp.MustCompile(`^(?:package \w+;?$|import |from \S+ import |#include|#!/|<[!?a-zA-Z]|diff --git |--- a/|use \w+(?:::|;)|// |/\*|"""|---$|# )`)
)

func classify(line string) level {
	if passingPattern.MatchString(line) {
		return levelNone
	}
	result := levelNone
	for _, match := range levelPattern.FindAllStringIndex(line, -1) {
		if isNegated(line[:match[0]]) || zeroPattern.MatchString(line[match[1]:]) {
			continue
		}
		result = max(result, wordLevel(line[match[0]:match[1]]))
	}
	return result
}

func wordLevel(word string) level {
	lowered := strings.ToLower(word)
	switch {
	case strings.HasPrefix(strings.TrimSpace(lowered), "not ok"), strings.ContainsAny(word, "✗✖×"):
		return levelFail
	case strings.HasPrefix(lowered, "warn"):
		return levelWarning
	case strings.HasPrefix(lowered, "fail"):
		return levelFail
	}
	return levelError
}

func isNegated(prefix string) bool {
	words := strings.Fields(prefix)
	if len(words) == 0 {
		return false
	}
	switch strings.ToLower(strings.TrimLeft(words[len(words)-1], "([,;")) {
	case "0", "zero", "no", "without":
		return true
	}
	return false
}

func cleanLine(line string) string {
	line = strings.TrimRight(ansiPattern.ReplaceAllString(line, ""), "\r \t")
	if !strings.Contains(line, "\r") {
		return line
	}
	segments := strings.Split(line, "\r")
	var kept []string
	for i, segment := range segments {
		if strings.TrimSpace(segment) != "" && (i == len(segments)-1 || classify(segment) != levelNone) {
			kept = append(kept, segment)
		}
	}
	return strings.Join(kept, " | ")
}

func isLog(text string) bool {
	total, dated, runner, traced := 0, 0, 0, false
	for line := range strings.Lines(text) {
		line = cleanLine(strings.TrimRight(line, "\n"))
		if line == "" {
			continue
		}
		if total == 0 && sourcePattern.MatchString(line) {
			return false
		}
		total++
		if logPattern.MatchString(line) {
			dated++
		}
		if runnerPattern.MatchString(line) {
			runner++
		}
		traced = traced || strings.HasPrefix(line, "Traceback (most recent call last)") || goroutinePattern.MatchString(line)
	}
	return total > 0 && (traced || runner >= 2 || dated*10 >= total*3)
}
