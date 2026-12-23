package session

import (
	"strings"
)

type buffer struct {
	uri        string
	text       string
	version    int
	dirty      bool
	current    bool
	sent       int
	seen       uint64
	pulled     int
	generation uint64
	reported   []any
}

func same(a, b string) bool {
	if a == b {
		return true
	}
	if !strings.Contains(a, "\r") && !strings.Contains(b, "\r") {
		return false
	}
	return strings.ReplaceAll(a, "\r\n", "\n") == strings.ReplaceAll(b, "\r\n", "\n")
}

func (d *document) unsaved() bool {
	open := d.buffers[d.latest]
	return open != nil && open.dirty
}

func (d *document) content() string {
	if d.unsaved() {
		return d.buffers[d.latest].text
	}
	return d.disk
}

func (d *document) match() {
	for _, open := range d.buffers {
		matches := same(open.text, d.text)
		if matches && !open.current {
			open.sent = d.version
		}
		open.current = matches
	}
}

func (d *document) detach(editor *Editor) {
	delete(d.buffers, editor)
	if d.latest != editor {
		return
	}
	d.latest = nil
	for other, open := range d.buffers {
		if d.latest == nil || open.dirty {
			d.latest = other
		}
	}
}

func (s *Session) unsavedText(path string) (string, bool) {
	s.syncing.Lock()
	defer s.syncing.Unlock()
	if open := s.documents[path]; open != nil && open.unsaved() {
		return open.text, true
	}
	return "", false
}

func (s *Session) edited() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.editors) > 0
}

func (s *Session) nudge() {
	for editor := range s.editors {
		select {
		case editor.wake <- struct{}{}:
		default:
		}
	}
}

func (s *Session) outdate() {
	s.generation++
	s.nudge()
}
