package runs

import (
	"bytes"
	"io"
	"os"
	"strings"
	"sync"
)

const MaxLogBytes = 10 << 20

type Log struct {
	mu      sync.Mutex
	path    string
	file    *os.File
	limit   int64
	size    int64
	dropped int64
	read    map[string]int64
}

func openLog(path string, limit int64) (*Log, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	return &Log{path: path, file: file, limit: limit, read: map[string]int64{}}, nil
}

func (l *Log) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return len(p), nil
	}
	data := p
	if int64(len(data)) > l.limit/2 {
		skipped := int64(len(data)) - l.limit/2
		data = data[skipped:]
		l.dropped += l.size + skipped
		if err := l.replace(nil); err != nil {
			return 0, err
		}
	} else if l.size+int64(len(data)) > l.limit {
		if err := l.dropOldest(); err != nil {
			return 0, err
		}
	}
	written, err := l.file.WriteAt(data, l.size)
	l.size += int64(written)
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

func (l *Log) dropOldest() error {
	start := l.size - l.limit/2
	kept := make([]byte, l.size-start)
	if _, err := l.file.ReadAt(kept, start); err != nil && err != io.EOF {
		return err
	}
	if line := bytes.IndexByte(kept, '\n'); line >= 0 {
		kept = kept[line+1:]
	}
	l.dropped += l.size - int64(len(kept))
	return l.replace(kept)
}

func (l *Log) replace(data []byte) error {
	if err := l.file.Truncate(0); err != nil {
		return err
	}
	l.size = int64(len(data))
	_, err := l.file.WriteAt(data, 0)
	return err
}

func (l *Log) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}

type Lines struct {
	Text    string
	Shown   int
	Matched int
	Dropped bool
}

func (l *Log) Tail(reader string, lines int, onlyNew bool, filter string) (Lines, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	data, err := os.ReadFile(l.path)
	if err != nil {
		return Lines{}, err
	}
	start := int64(0)
	if onlyNew {
		start = max(l.read[reader]-l.dropped, 0)
	}
	result := selectLines(data[min(start, int64(len(data))):], lines, filter)
	result.Dropped = onlyNew && l.read[reader] < l.dropped || !onlyNew && l.dropped > 0
	l.read[reader] = l.dropped + int64(len(data))
	return result, nil
}

func selectLines(data []byte, lines int, filter string) Lines {
	text := strings.TrimRight(strings.ToValidUTF8(string(data), "\uFFFD"), "\n")
	if text == "" {
		return Lines{}
	}
	all := strings.Split(text, "\n")
	if filter != "" {
		filter = strings.ToLower(filter)
		matching := all[:0]
		for _, line := range all {
			if strings.Contains(strings.ToLower(line), filter) {
				matching = append(matching, line)
			}
		}
		all = matching
	}
	result := Lines{Matched: len(all)}
	if lines > 0 && len(all) > lines {
		all = all[len(all)-lines:]
	}
	result.Shown, result.Text = len(all), strings.Join(all, "\n")
	return result
}
