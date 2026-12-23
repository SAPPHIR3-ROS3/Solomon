package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
)

const watchInterval = 2 * time.Second

type Editor struct {
	session  *Session
	language string
	deliver  func(any) error
	wake     chan struct{}
	ctx      context.Context
	cancel   context.CancelFunc
	stopped  chan struct{}
	paths    map[string]string
	mu       sync.Mutex
	requests map[string]context.CancelFunc
	pulling  context.CancelFunc
}

func (s *Session) Attach(language string, deliver func(any) error) *Editor {
	ctx, cancel := context.WithCancel(context.Background())
	editor := &Editor{
		session: s, language: language, deliver: deliver, wake: make(chan struct{}, 1), ctx: ctx, cancel: cancel,
		stopped: make(chan struct{}), paths: map[string]string{}, requests: map[string]context.CancelFunc{},
	}
	s.mu.Lock()
	s.editors[editor] = true
	s.mu.Unlock()
	go editor.watch()
	return editor
}

func (e *Editor) Done() <-chan struct{} { return e.session.conn.done }

func (e *Editor) Detach() {
	e.cancel()
	<-e.stopped
	s := e.session
	s.mu.Lock()
	delete(s.editors, e)
	s.mu.Unlock()
	s.syncing.Lock()
	defer s.syncing.Unlock()
	for _, path := range e.paths {
		_ = s.leave(path, e)
	}
}

func (s *Session) leave(path string, editor *Editor) error {
	open := s.documents[path]
	if open == nil || open.buffers[editor] == nil {
		return nil
	}
	open.detach(editor)
	if open.missing && len(open.buffers) == 0 {
		return s.close(open)
	}
	return s.update(open)
}

func (e *Editor) path(uri string) (string, error) {
	path, ok := programming.DocumentPath(uri)
	if !ok {
		return "", fmt.Errorf("%q is not a file", uri)
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	relative, err := filepath.Rel(e.session.root, path)
	if err != nil || !filepath.IsLocal(relative) {
		return "", fmt.Errorf("%s is outside the project", path)
	}
	return path, nil
}

func (e *Editor) Handle(data []byte) error {
	var incoming message
	if err := json.Unmarshal(data, &incoming); err != nil {
		return err
	}
	if incoming.Method == "" {
		return nil
	}
	if incoming.ID == nil {
		return e.notified(incoming.Method, incoming.Params)
	}
	switch incoming.Method {
	case "initialize":
		return e.greet(incoming.ID)
	case "shutdown", "solomon/synchronize":
		return e.reply(incoming.ID, nil, nil)
	case "textDocument/completion", "textDocument/hover", "completionItem/resolve":
		return e.forward(incoming)
	}
	return e.reply(incoming.ID, nil, &ResponseError{Code: codeMethodNotFound, Message: "Unsupported editor request"})
}

func (e *Editor) reply(id *json.RawMessage, result json.RawMessage, failure *ResponseError) error {
	response := map[string]any{"jsonrpc": "2.0", "id": id}
	if failure != nil {
		response["error"] = failure
	} else {
		response["result"] = result
	}
	return e.deliver(response)
}

func (e *Editor) greet(id *json.RawMessage) error {
	if e.session.encoding != "utf-16" {
		return e.reply(id, nil, &ResponseError{Code: -32603, Message: "Language server requires an unsupported position encoding"})
	}
	capabilities := map[string]any{}
	for name, value := range e.session.capabilities {
		capabilities[name] = value
	}
	capabilities["positionEncoding"] = "utf-16"
	capabilities["textDocumentSync"] = map[string]any{"openClose": true, "change": 1, "save": map[string]any{"includeText": true}}
	result, err := json.Marshal(map[string]any{"capabilities": capabilities})
	if err != nil {
		return err
	}
	return e.reply(id, result, nil)
}

func (e *Editor) forward(incoming message) error {
	params := map[string]json.RawMessage{}
	if err := json.Unmarshal(incoming.Params, &params); err != nil {
		return err
	}
	s := e.session
	s.syncing.Lock()
	if raw, ok := params["textDocument"]; ok {
		var target struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(raw, &target); err != nil {
			s.syncing.Unlock()
			return err
		}
		path := e.paths[target.URI]
		open := s.documents[path]
		if open == nil || open.buffers[e] == nil || !open.buffers[e].current {
			s.syncing.Unlock()
			return e.reply(incoming.ID, nil, nil)
		}
		params["textDocument"], _ = json.Marshal(identifier(path))
	}
	wait, err := s.conn.issue(incoming.Method, params)
	s.syncing.Unlock()
	if err != nil {
		return s.explain(err)
	}
	ctx, cancel := context.WithTimeout(e.ctx, time.Minute)
	key := string(*incoming.ID)
	e.mu.Lock()
	e.requests[key] = cancel
	e.mu.Unlock()
	go func() {
		result, err := wait(ctx)
		cancel()
		e.mu.Lock()
		delete(e.requests, key)
		e.mu.Unlock()
		var failure *ResponseError
		if err != nil && !errors.As(err, &failure) {
			failure = &ResponseError{Code: -32603, Message: err.Error()}
		}
		_ = e.reply(incoming.ID, result, failure)
	}()
	return nil
}

func (e *Editor) notified(method string, raw json.RawMessage) error {
	var params struct {
		ID           json.RawMessage `json:"id"`
		TextDocument struct {
			URI     string  `json:"uri"`
			Version int     `json:"version"`
			Text    *string `json:"text"`
		} `json:"textDocument"`
		Changes []struct {
			Range *Range `json:"range"`
			Text  string `json:"text"`
		} `json:"contentChanges"`
	}
	switch method {
	case "$/cancelRequest", "textDocument/didOpen", "textDocument/didChange", "textDocument/didSave", "textDocument/didClose":
	default:
		return nil
	}
	if err := json.Unmarshal(raw, &params); err != nil {
		return err
	}
	if method == "$/cancelRequest" {
		e.mu.Lock()
		defer e.mu.Unlock()
		if cancel := e.requests[string(params.ID)]; cancel != nil {
			cancel()
		}
		return nil
	}
	uri := params.TextDocument.URI
	s := e.session
	s.syncing.Lock()
	defer s.syncing.Unlock()
	if method == "textDocument/didOpen" {
		path, err := e.path(uri)
		if err != nil {
			return err
		}
		if params.TextDocument.Text == nil {
			return fmt.Errorf("didOpen has no text")
		}
		return e.open(path, uri, *params.TextDocument.Text, params.TextDocument.Version)
	}
	path := e.paths[uri]
	open := s.documents[path]
	if open == nil || open.buffers[e] == nil {
		return nil
	}
	held := open.buffers[e]
	switch method {
	case "textDocument/didClose":
		delete(e.paths, uri)
		return s.leave(path, e)
	case "textDocument/didSave":
		if err := s.refresh(); err != nil {
			return err
		}
		held.dirty = open.missing || !same(held.text, open.disk)
		if err := s.update(open); err != nil {
			return err
		}
		return s.conn.notify(method, map[string]any{"textDocument": identifier(path), "text": open.text})
	}
	for _, change := range params.Changes {
		if change.Range != nil {
			return fmt.Errorf("incremental document changes are not supported")
		}
		held.text = change.Text
	}
	held.version, held.current = params.TextDocument.Version, false
	held.dirty = open.missing || !same(held.text, open.disk)
	return e.edited(open)
}

func (e *Editor) open(path, uri, text string, version int) error {
	s := e.session
	e.paths[uri] = path
	open, exists := s.documents[path]
	if !exists {
		disk, now, err := read(path)
		open = &document{path: path, language: e.language, disk: disk, stamp: now, missing: err != nil}
	}
	if open.buffers == nil {
		open.buffers = map[*Editor]*buffer{}
	}
	open.used = time.Now()
	open.buffers[e] = &buffer{uri: uri, text: text, version: version, dirty: open.missing || !same(text, open.disk)}
	if !exists {
		open.latest = e
		if err := s.begin(open); err != nil {
			return err
		}
	}
	return e.edited(open)
}

func (e *Editor) edited(open *document) error {
	if open.buffers[e].dirty || !open.unsaved() {
		open.latest = e
	}
	e.interrupt()
	if err := e.session.update(open); err != nil {
		return err
	}
	e.session.mu.Lock()
	defer e.session.mu.Unlock()
	e.session.nudge()
	return nil
}

func (e *Editor) interrupt() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.pulling != nil {
		e.pulling()
	}
}

func (e *Editor) watch() {
	defer close(e.stopped)
	timer := time.NewTimer(watchInterval)
	defer timer.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-e.Done():
			return
		case <-e.wake:
			for _, path := range e.held() {
				e.report(path)
			}
		case <-timer.C:
			timer.Reset(max(watchInterval, 40*e.poll()))
		}
	}
}

func (e *Editor) held() []string {
	e.session.syncing.Lock()
	defer e.session.syncing.Unlock()
	paths := make([]string, 0, len(e.paths))
	for path := range maps.Values(e.paths) {
		paths = append(paths, path)
	}
	return paths
}

func (e *Editor) poll() time.Duration {
	s := e.session
	s.syncing.Lock()
	defer s.syncing.Unlock()
	started := time.Now()
	if started.Sub(s.refreshed) < watchInterval/2 {
		return 0
	}
	_ = s.refresh()
	return time.Since(started)
}

func (e *Editor) report(path string) {
	s := e.session
	pushed := false
	if s.supports("diagnosticProvider") {
		pushed = e.pull(path)
	}
	s.syncing.Lock()
	open := s.documents[path]
	if open == nil || open.buffers[e] == nil || !open.buffers[e].current {
		s.syncing.Unlock()
		return
	}
	held := open.buffers[e]
	s.mu.Lock()
	latest := s.published[path]
	s.mu.Unlock()
	diagnostics := append([]any{}, held.reported...)
	if latest.tick > held.seen && latest.tick > open.sent && (latest.version == nil || *latest.version >= held.sent) {
		held.seen, pushed = latest.tick, true
	}
	if latest.version == nil || *latest.version >= held.sent {
		for _, raw := range latest.raw {
			diagnostics = append(diagnostics, raw)
		}
	}
	params := map[string]any{"uri": held.uri, "version": held.version, "diagnostics": diagnostics}
	s.syncing.Unlock()
	if pushed {
		_ = e.deliver(map[string]any{"jsonrpc": "2.0", "method": "textDocument/publishDiagnostics", "params": params})
	}
}

func (e *Editor) pull(path string) bool {
	s := e.session
	s.syncing.Lock()
	open := s.documents[path]
	s.mu.Lock()
	generation := s.generation
	s.mu.Unlock()
	if open == nil || open.buffers[e] == nil || !open.buffers[e].current || open.buffers[e].pulled == open.version && open.buffers[e].generation == generation {
		s.syncing.Unlock()
		return false
	}
	version := open.version
	if open.buffers[e].pulled != version {
		open.buffers[e].reported = nil
	}
	ctx, cancel := context.WithTimeout(e.ctx, time.Minute)
	defer cancel()
	e.mu.Lock()
	e.pulling = cancel
	e.mu.Unlock()
	wait, err := s.conn.issue("textDocument/diagnostic", s.diagnosticRequest(path))
	s.syncing.Unlock()
	if err != nil {
		return false
	}
	raw, err := wait(ctx)
	var failure *ResponseError
	if errors.As(err, &failure) && (failure.Code == codeContentModified || failure.Code == codeServerCancelled) {
		time.AfterFunc(250*time.Millisecond, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.nudge()
		})
		return false
	}
	var result struct {
		Items []any `json:"items"`
	}
	if err == nil && !isNull(raw) {
		err = json.Unmarshal(raw, &result)
	}
	s.syncing.Lock()
	defer s.syncing.Unlock()
	if s.documents[path] != open || open.version != version || open.buffers[e] == nil || errors.Is(err, context.Canceled) {
		return false
	}
	held := open.buffers[e]
	held.pulled, held.generation = version, generation
	if err != nil {
		return false
	}
	held.reported = result.Items
	return true
}
