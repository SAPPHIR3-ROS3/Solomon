package session

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Document struct {
	Path    string
	Text    string
	Unsaved bool
	session *Session
}

func units(r rune, encoding string) int {
	switch encoding {
	case "utf-8":
		return utf8.RuneLen(r)
	case "utf-16":
		if r > 0xFFFF {
			return 2
		}
	}
	return 1
}

func lineBounds(text string, line int) (int, int, bool) {
	start := 0
	for ; line > 0; line-- {
		next := strings.IndexByte(text[start:], '\n')
		if next < 0 {
			return len(text), len(text), false
		}
		start += next + 1
	}
	end := len(text)
	if next := strings.IndexByte(text[start:], '\n'); next >= 0 {
		end = start + next
	}
	if end > start && text[end-1] == '\r' {
		end--
	}
	return start, end, true
}

func offset(text string, position Position, encoding string) int {
	start, end, ok := lineBounds(text, position.Line)
	if !ok {
		return end
	}
	remaining := position.Character
	for index, r := range text[start:end] {
		if remaining <= 0 {
			return start + index
		}
		remaining -= units(r, encoding)
	}
	return end
}

func position(text string, offset int, encoding string) Position {
	start := strings.LastIndexByte(text[:offset], '\n') + 1
	result := Position{Line: strings.Count(text[:start], "\n")}
	for _, r := range text[start:offset] {
		result.Character += units(r, encoding)
	}
	return result
}

func column(text string, position Position, encoding string) int {
	start, _, _ := lineBounds(text, position.Line)
	return utf8.RuneCountInString(text[start:max(start, offset(text, position, encoding))]) + 1
}

func lineText(text string, line int) string {
	start, end, _ := lineBounds(text, line)
	value := strings.TrimSpace(text[start:end])
	if runes := []rune(value); len(runes) > 240 {
		value = string(runes[:240]) + "…"
	}
	return value
}

func wordCharacter(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func findWord(text, word string) int {
	first, _ := utf8.DecodeRuneInString(word)
	last, _ := utf8.DecodeLastRuneInString(word)
	for from := 0; from <= len(text); {
		index := strings.Index(text[from:], word)
		if index < 0 {
			return -1
		}
		index += from
		before, _ := utf8.DecodeLastRuneInString(text[:index])
		after, _ := utf8.DecodeRuneInString(text[index+len(word):])
		if !(index > 0 && wordCharacter(first) && wordCharacter(before)) &&
			!(index+len(word) < len(text) && wordCharacter(last) && wordCharacter(after)) {
			return index
		}
		from = index + len(word)
	}
	return -1
}

type Target struct {
	Line, Column       int
	EndLine, EndColumn int
	Symbol             string
}

func (d Document) at(line, column int) (Position, error) {
	start, end, ok := lineBounds(d.Text, line-1)
	if line < 1 || !ok {
		return Position{}, fmt.Errorf("line %d is outside %s", line, d.Path)
	}
	offset := start
	for range column - 1 {
		if offset >= end {
			break
		}
		_, size := utf8.DecodeRuneInString(d.Text[offset:end])
		offset += size
	}
	return position(d.Text, offset, d.session.encoding), nil
}

func (d Document) span(target Target) (Range, error) {
	last := strings.Count(d.Text, "\n")
	if target.Line <= 0 {
		return Range{End: position(d.Text, len(d.Text), d.session.encoding)}, nil
	}
	start, err := d.at(target.Line, max(target.Column, 1))
	if err != nil {
		return Range{}, err
	}
	endLine, endColumn := target.EndLine, target.EndColumn
	if endLine <= 0 {
		endLine = target.Line
	}
	if endLine < target.Line || endLine > last+1 {
		return Range{}, fmt.Errorf("endLine %d is outside %s", endLine, d.Path)
	}
	if endColumn <= 0 {
		lineStart, lineEnd, _ := lineBounds(d.Text, endLine-1)
		endColumn = utf8.RuneCountInString(d.Text[lineStart:lineEnd]) + 1
	}
	end, err := d.at(endLine, endColumn)
	if err == nil && (end.Line < start.Line || end.Line == start.Line && end.Character < start.Character) {
		err = fmt.Errorf("the end position precedes the start position")
	}
	return Range{Start: start, End: end}, err
}
