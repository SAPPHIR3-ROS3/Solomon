package tools

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
)

type textLine struct {
	path   string
	number int
	text   string
}

func (l textLine) String() string {
	return fmt.Sprintf("%s:%d:%s", l.path, l.number, l.text)
}

type textScan struct {
	re        *regexp.Regexp
	mode      string
	multiline bool
	before    int
	after     int
	limit     *headLimiter

	mu     sync.Mutex
	lines  []textLine
	counts map[string]int
	files  map[string]struct{}
}

func (s *textScan) file(ctx context.Context, c fileCandidate) {
	f, err := os.Open(c.AbsPath)
	if err != nil {
		return
	}
	defer f.Close()
	if s.multiline {
		s.scanWhole(ctx, c.RelPath, f)
		return
	}
	s.scanLines(ctx, c.RelPath, f)
}

func (s *textScan) scanLines(ctx context.Context, path string, r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	var previous, found []textLine
	defer func() { s.addLines(found) }()
	pending := 0
	limited := false
	for number := 1; sc.Scan(); number++ {
		if ctx.Err() != nil {
			return
		}
		line := textLine{path: path, number: number, text: sc.Text()}
		if !limited && s.re.MatchString(line.text) {
			if s.limit.allow() {
				if s.mode != "content" {
					s.addMatch(path)
					if s.mode == "files_with_matches" {
						return
					}
					continue
				}
				found = append(found, previous...)
				found = append(found, line)
				previous = nil
				pending = s.after
				continue
			}
			limited = true
		}
		if pending > 0 {
			found = append(found, line)
			pending--
			continue
		}
		if limited {
			return
		}
		if s.before > 0 {
			previous = append(previous, line)
			if len(previous) > s.before {
				previous = previous[1:]
			}
		}
	}
}

func (s *textScan) scanWhole(ctx context.Context, path string, r io.Reader) {
	data, err := io.ReadAll(r)
	if err != nil {
		return
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	var found []textLine
	defer func() { s.addLines(found) }()
	next, offset, line := 0, 0, 0
	for _, match := range s.re.FindAllStringIndex(text, -1) {
		if ctx.Err() != nil || !s.limit.allow() {
			return
		}
		if s.mode != "content" {
			s.addMatch(path)
			if s.mode == "files_with_matches" {
				return
			}
			continue
		}
		line += strings.Count(text[offset:match[0]], "\n")
		offset = match[0]
		last := line + strings.Count(strings.TrimSuffix(text[match[0]:match[1]], "\n"), "\n")
		for i := max(next, line-s.before); i <= min(last+s.after, len(lines)-1); i++ {
			found = append(found, textLine{path: path, number: i + 1, text: lines[i]})
			next = i + 1
		}
	}
}

func (s *textScan) addMatch(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts[path]++
	s.files[path] = struct{}{}
}

func (s *textScan) addLines(lines []textLine) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = append(s.lines, lines...)
}

func (s *textScan) output() string {
	sort.Slice(s.lines, func(i, j int) bool {
		if s.lines[i].path != s.lines[j].path {
			return s.lines[i].path < s.lines[j].path
		}
		return s.lines[i].number < s.lines[j].number
	})
	rows := make([]string, len(s.lines))
	for i, line := range s.lines {
		rows[i] = line.String()
	}
	return strings.Join(rows, "\n")
}
