package filedigest

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
)

const (
	openTag       = "<file_digest>"
	closeTag      = "</file_digest>"
	maxCharacters = 32000
	maxFiles      = 40
	maxFactsRunes = 1000
)

const Request = "\n\nAfter the summary, add one block about the files the assistant read or changed and still needs to continue the work, most needed first. It replaces reading those files again:\n" +
	openTag + `
path: path of the file, as in the transcript
facts: what was learned from the file and matters for the open work
from: first needed line
to: last needed line
` + closeTag + `

- Repeat path for each file, and from/to for each needed part of the same file. Leave from/to out when the facts are enough.
- Solomon copies the lines between from and to out of the current file, so never paste code in facts.
- Needed parts are the code still to change, the signatures and types to use, the values and rules to respect. Pick the smallest parts that make reading the file again unnecessary, not whole files.
- from and to are one whole line each, copied from the file with its indentation and without line numbers. from must appear only once in the file.
- An earlier summary in the transcript may already list files with their lines: carry over those still needed.
- Leave out files that are no longer needed. Write no block if none is.
- The summary does not mention the block and does not repeat its contents.`

const heading = "Files already read. The numbered lines were copied from the files when this summary was written: use them instead of reading the files again. Read only other parts, with startLine and endLine."

type ReadFile func(path string) (resolved, content string, err error)

type file struct {
	path   string
	facts  []string
	quotes []quote
}

type quote struct {
	from, to string
}

func Useful(messages []chatstore.Message) bool {
	return slices.ContainsFunc(messages, func(message chatstore.Message) bool {
		return message.Role == "tool" || chatstore.IsCompactionSummary(message)
	})
}

func Take(answer string) (summary, block string) {
	before, rest, found := strings.Cut(answer, openTag)
	if !found {
		return answer, ""
	}
	if end := strings.LastIndex(rest, closeTag); end >= 0 {
		return strings.TrimSpace(before + rest[end+len(closeTag):]), rest[:end]
	}
	return strings.TrimSpace(before), rest
}

func parse(block string) []file {
	var files []file
	inFacts := false
	for line := range strings.Lines(block) {
		line = strings.TrimRight(line, "\r\n")
		key, value, _ := strings.Cut(line, ":")
		if key == "path" {
			inFacts = false
			if path := strings.Trim(strings.TrimSpace(value), "`"); path != "" {
				files = append(files, file{path: path})
			}
			continue
		}
		if len(files) == 0 {
			continue
		}
		current := &files[len(files)-1]
		value = strings.TrimPrefix(value, " ")
		switch key {
		case "facts":
			inFacts = true
			current.facts = append(current.facts, value)
		case "from":
			inFacts = false
			current.quotes = append(current.quotes, quote{from: value})
		case "to":
			inFacts = false
			if count := len(current.quotes); count > 0 {
				current.quotes[count-1].to = value
			}
		default:
			if inFacts {
				current.facts = append(current.facts, line)
			}
		}
	}
	return files
}

func Render(block string, thresholdTokens int64, read ReadFile) string {
	budget := maxCharacters
	if thresholdTokens > 0 {
		budget = int(min(int64(budget), thresholdTokens/4))
	}
	var sections []string
	for _, entry := range merge(parse(block), read) {
		section := entry.render(budget)
		if section == "" {
			continue
		}
		size := utf8.RuneCountInString(section)
		if size > budget {
			break
		}
		budget -= size
		sections = append(sections, section)
	}
	if len(sections) == 0 {
		return ""
	}
	return heading + "\n\n" + strings.Join(sections, "\n\n")
}

type entry struct {
	path     string
	facts    string
	lines    []string
	readable bool
	parts    []part
}

func merge(files []file, read ReadFile) []*entry {
	var entries []*entry
	known := map[string]*entry{}
	for _, found := range files {
		path, content, err := read(found.path)
		if err != nil {
			path = found.path
		}
		current := known[path]
		if current == nil {
			if len(entries) == maxFiles {
				break
			}
			current = &entry{path: path, readable: err == nil}
			if err == nil {
				current.lines = splitLines(content)
			}
			known[path] = current
			entries = append(entries, current)
		}
		facts := strings.TrimSpace(strings.Join(found.facts, "\n"))
		current.facts = strings.TrimSpace(current.facts + "\n" + facts)
		for _, wanted := range found.quotes {
			if located, ok := locate(current.lines, wanted); ok {
				current.parts = append(current.parts, located)
			}
		}
	}
	for _, current := range entries {
		current.parts = join(current.parts)
		if runes := []rune(current.facts); len(runes) > maxFactsRunes {
			current.facts = string(runes[:maxFactsRunes]) + "…"
		}
	}
	return entries
}

func (e *entry) render(budget int) string {
	if e.facts == "" && len(e.parts) == 0 {
		return ""
	}
	state := fmt.Sprintf("%d lines", len(e.lines))
	if !e.readable {
		state = "not readable now"
	}
	text := fmt.Sprintf("### %s (%s)", e.path, state)
	if e.facts != "" {
		text += "\n" + e.facts
	}
	room := budget - utf8.RuneCountInString(text)
	var shown, left []string
	for _, wanted := range e.parts {
		copied := wanted.copy(e.lines)
		size := utf8.RuneCountInString(copied)
		if size > room {
			left = append(left, wanted.String())
			continue
		}
		room -= size
		shown = append(shown, copied)
	}
	if len(shown) > 0 {
		text += "\n```\n" + strings.Join(shown, "\n…\n") + "\n```"
	}
	if len(left) > 0 {
		text += "\nAlso needed, not copied: lines " + strings.Join(left, ", ")
	}
	return text
}
