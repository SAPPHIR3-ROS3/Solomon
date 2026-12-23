package session

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
)

const (
	maxDocumentSize  = 8 << 20
	maxOpenDocuments = 64
	maxWatchedFiles  = 100000
)

type stamp struct {
	modified time.Time
	size     int64
}

type document struct {
	path     string
	language string
	text     string
	disk     string
	missing  bool
	version  int
	stamp    stamp
	buffers  map[*Editor]*buffer
	latest   *Editor
	sent     uint64
	sentAt   time.Time
	used     time.Time
	dirty    bool
}

type publication struct {
	raw     []json.RawMessage
	version *int
	tick    uint64
	at      time.Time
}

func scan(root string) (map[string]stamp, bool) {
	files := map[string]stamp{}
	complete := true
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "__pycache__" || name == "target") {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		if len(files) >= maxWatchedFiles {
			complete = false
			return filepath.SkipAll
		}
		if info, err := entry.Info(); err == nil {
			files[path] = stamp{info.ModTime(), info.Size()}
		}
		return nil
	})
	return files, complete
}

func read(path string) (string, stamp, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", stamp{}, err
	}
	if !info.Mode().IsRegular() {
		return "", stamp{}, fmt.Errorf("%s is not a regular file", path)
	}
	if info.Size() > maxDocumentSize {
		return "", stamp{}, fmt.Errorf("%s is larger than %d MiB", path, maxDocumentSize>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", stamp{}, err
	}
	if !utf8.Valid(data) {
		return "", stamp{}, fmt.Errorf("%s is not UTF-8 text", path)
	}
	return string(data), stamp{info.ModTime(), info.Size()}, nil
}

func (s *Session) advance() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tick++
	return s.tick
}

func (s *Session) refresh() error {
	changed := false
	current, complete := scan(s.root)
	if complete {
		var events []map[string]any
		event := func(path string, kind int) {
			events = append(events, map[string]any{"uri": programming.DocumentURI(path), "type": kind})
		}
		for path, now := range current {
			if before, ok := s.files[path]; !ok {
				event(path, 1)
			} else if before != now {
				event(path, 2)
			}
		}
		for path := range s.files {
			if _, ok := current[path]; !ok {
				event(path, 3)
			}
		}
		s.files = current
		if len(events) > 0 {
			changed = true
			if err := s.conn.notify("workspace/didChangeWatchedFiles", map[string]any{"changes": events}); err != nil {
				return s.explain(err)
			}
		}
	}
	for path, open := range s.documents {
		info, err := os.Stat(path)
		if err == nil && (stamp{info.ModTime(), info.Size()}) == open.stamp {
			continue
		}
		text, now, err := read(path)
		if err != nil {
			if open.missing {
				continue
			}
			changed = true
			if len(open.buffers) == 0 {
				if err := s.close(open); err != nil {
					return err
				}
				continue
			}
			open.missing, open.stamp, open.disk = true, stamp{}, ""
		} else {
			changed = true
			open.missing, open.stamp, open.disk = false, now, text
		}
		for _, buffer := range open.buffers {
			buffer.dirty = open.missing || buffer.dirty && !same(buffer.text, open.disk)
		}
		before := open.version
		if err := s.update(open); err != nil {
			return err
		}
		if open.version == before || open.unsaved() {
			continue
		}
		if err := s.conn.notify("textDocument/didSave", map[string]any{"textDocument": identifier(path), "text": open.text}); err != nil {
			return s.explain(err)
		}
	}
	s.refreshed = time.Now()
	if changed {
		tick := s.advance()
		s.mu.Lock()
		s.changedAt = tick
		s.outdate()
		s.mu.Unlock()
		s.settle(150 * time.Millisecond)
	}
	return nil
}

func (s *Session) update(open *document) error {
	if text := open.content(); !same(text, open.text) {
		open.text = text
		if err := s.send(open); err != nil {
			return s.explain(err)
		}
	}
	open.match()
	return nil
}

func (s *Session) send(open *document) error {
	open.version++
	open.sent, open.sentAt = s.advance(), time.Now()
	return s.conn.notify("textDocument/didChange", map[string]any{
		"textDocument":   map[string]any{"uri": programming.DocumentURI(open.path), "version": open.version},
		"contentChanges": []map[string]any{{"text": open.text}},
	})
}

func (s *Session) close(open *document) error {
	delete(s.documents, open.path)
	s.mu.Lock()
	delete(s.published, open.path)
	s.mu.Unlock()
	return s.conn.notify("textDocument/didClose", map[string]any{"textDocument": identifier(open.path)})
}

func identifier(path string) map[string]any {
	return map[string]any{"uri": programming.DocumentURI(path)}
}

func (s *Session) sync(paths []string, language string) ([]document, error) {
	s.syncing.Lock()
	defer s.syncing.Unlock()
	if err := s.refresh(); err != nil {
		return nil, err
	}
	result := make([]document, 0, len(paths))
	for _, path := range paths {
		open, err := s.open(path, language)
		if err != nil {
			return nil, err
		}
		current := *open
		current.dirty = open.unsaved()
		result = append(result, current)
	}
	return result, nil
}

func (s *Session) open(path, language string) (*document, error) {
	if open, ok := s.documents[path]; ok {
		open.used = time.Now()
		return open, nil
	}
	text, now, err := read(path)
	if err != nil {
		return nil, err
	}
	open := &document{path: path, language: language, disk: text, stamp: now}
	return open, s.begin(open)
}

func (s *Session) begin(open *document) error {
	for len(s.documents) >= maxOpenDocuments {
		var oldest *document
		for _, candidate := range s.documents {
			if len(candidate.buffers) == 0 && (oldest == nil || candidate.used.Before(oldest.used)) {
				oldest = candidate
			}
		}
		if oldest == nil {
			break
		}
		if err := s.close(oldest); err != nil {
			return s.explain(err)
		}
	}
	open.text, open.version = open.content(), 1
	open.used, open.sent, open.sentAt = time.Now(), s.advance(), time.Now()
	s.documents[open.path] = open
	open.match()
	if err := s.conn.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": programming.DocumentURI(open.path), "languageId": open.language, "version": 1, "text": open.text,
	}}); err != nil {
		return s.explain(err)
	}
	s.settle(300 * time.Millisecond)
	return nil
}

func (s *Session) Open(ctx context.Context, language string, paths ...string) ([]Document, bool, error) {
	open, err := s.sync(paths, language)
	if err != nil {
		return nil, false, err
	}
	documents := make([]Document, len(open))
	for i, entry := range open {
		documents[i] = Document{Path: entry.path, Text: entry.text, Unsaved: entry.dirty, session: s}
	}
	return documents, s.ready(ctx), nil
}
