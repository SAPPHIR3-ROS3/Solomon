package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
)

type Launcher func(ctx context.Context, cmd *exec.Cmd) (start func() error, cleanup func(), err error)

type Options struct {
	Root     string
	Server   programming.Server
	Language config.ProgrammingLanguage
	Scope    string
	Launch   Launcher
}

type Session struct {
	root     string
	server   programming.Server
	settings map[string]any
	conn     *connection
	stop     func()
	exited   chan struct{}
	errors   *tail

	capabilities map[string]json.RawMessage
	encoding     string

	syncing   sync.Mutex
	files     map[string]stamp
	documents map[string]*document
	refreshed time.Time

	mu          sync.Mutex
	signal      chan struct{}
	tick        uint64
	changedAt   uint64
	published   map[string]publication
	analyzed    uint64
	busy        map[string]bool
	quiescent   bool
	settled     time.Time
	registered  map[string]bool
	executing   sync.Mutex
	collecting  bool
	serverEdits []json.RawMessage
	editors     map[*Editor]bool
	generation  uint64
}

func start(ctx context.Context, options Options) (*Session, error) {
	lifetime, cancel := context.WithCancel(context.Background())
	cmd := childproc.CommandContext(lifetime, options.Server.Command[0], options.Server.Command[1:]...)
	cmd.Dir = options.Root
	cmd.WaitDelay = 2 * time.Second
	log := &tail{}
	begin, cleanup := cmd.Start, func() {}
	if options.Launch != nil {
		var err error
		if begin, cleanup, err = options.Launch(ctx, cmd); err != nil {
			cancel()
			return nil, err
		}
	}
	fail := func(err error) (*Session, error) {
		cancel()
		cleanup()
		return nil, fmt.Errorf("start %s: %w", filepath.Base(options.Server.Command[0]), err)
	}
	cmd.Stderr = log
	input, err := cmd.StdinPipe()
	if err != nil {
		return fail(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		return fail(err)
	}
	if err := begin(); err != nil {
		return fail(err)
	}
	exited := make(chan struct{})
	s := &Session{
		exited: exited, root: options.Root, server: options.Server, settings: options.Language.Settings,
		conn: newConnection(input), errors: log, encoding: "utf-16",
		documents: map[string]*document{}, signal: make(chan struct{}), published: map[string]publication{},
		busy: map[string]bool{}, registered: map[string]bool{}, quiescent: true, editors: map[*Editor]bool{},
	}
	s.conn.onRequest, s.conn.onNotify = s.handleRequest, s.handleNotification
	go func() {
		s.conn.listen(output)
		cancel()
		_ = cmd.Wait()
		cleanup()
		close(exited)
	}()
	s.stop = sync.OnceFunc(func() {
		farewell, done := context.WithTimeout(context.Background(), time.Second)
		defer done()
		if _, err := s.conn.send(farewell, "shutdown", nil); err == nil {
			_ = s.conn.notify("exit", nil)
		}
		_ = input.Close()
		select {
		case <-exited:
		case <-farewell.Done():
			cancel()
			<-exited
		}
	})
	s.files, _ = scan(options.Root)
	greeting, done := context.WithTimeout(ctx, 90*time.Second)
	defer done()
	if err := s.initialize(greeting, options.Language.InitializationOptions); err != nil {
		s.stop()
		return nil, s.explain(err)
	}
	return s, nil
}

func (s *Session) initialize(ctx context.Context, options map[string]any) error {
	if options == nil {
		options = map[string]any{}
	}
	raw, err := s.conn.request(ctx, "initialize", map[string]any{
		"processId": nil, "clientInfo": map[string]any{"name": "Solomon"},
		"rootUri": programming.DocumentURI(s.root), "rootPath": s.root, "workspaceFolders": s.folders(),
		"initializationOptions": options, "capabilities": clientCapabilities(),
	})
	if err != nil {
		return err
	}
	var result struct {
		Capabilities map[string]json.RawMessage `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return fmt.Errorf("invalid initialize response: %w", err)
	}
	s.capabilities = result.Capabilities
	if value, ok := s.capabilities["positionEncoding"]; ok && !isNull(value) {
		if err := json.Unmarshal(value, &s.encoding); err != nil {
			return err
		}
	}
	switch s.encoding {
	case "utf-8", "utf-16", "utf-32":
	default:
		return fmt.Errorf("unsupported position encoding %q", s.encoding)
	}
	if err := s.conn.notify("initialized", map[string]any{}); err != nil {
		return err
	}
	s.settle(time.Second)
	return s.conn.notify("workspace/didChangeConfiguration", map[string]any{"settings": s.configuration("")})
}

func (s *Session) folders() []map[string]any {
	return []map[string]any{{"uri": programming.DocumentURI(s.root), "name": filepath.Base(s.root)}}
}

func (s *Session) configuration(section string) any {
	var value any = s.settings
	if s.settings == nil {
		value = map[string]any{}
	}
	if section == "" {
		return value
	}
	for key := range strings.SplitSeq(section, ".") {
		branch, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = branch[key]
	}
	return value
}

func (s *Session) Name() string {
	return filepath.Base(s.server.Command[0])
}

func (s *Session) closed() bool {
	select {
	case <-s.conn.done:
		return true
	default:
		return false
	}
}

func (s *Session) explain(err error) error {
	if errors.Is(err, ErrClosed) {
		select {
		case <-s.exited:
		case <-time.After(3 * time.Second):
		}
		if text := s.errors.String(); text != "" {
			return fmt.Errorf("%s: %w: %s", s.Name(), err, text)
		}
	}
	return fmt.Errorf("%s: %w", s.Name(), err)
}

func (s *Session) supports(capability string) bool {
	value, ok := s.capabilities[capability]
	return ok && !isNull(value) && string(value) != "false"
}

func (s *Session) option(capability, name string) bool {
	var options map[string]json.RawMessage
	return json.Unmarshal(s.capabilities[capability], &options) == nil && string(options[name]) == "true"
}

func (s *Session) request(ctx context.Context, method string, params, result any) error {
	raw, err := s.conn.request(ctx, method, params)
	if err != nil {
		return s.explain(err)
	}
	if isNull(raw) || result == nil {
		return nil
	}
	if err := json.Unmarshal(raw, result); err != nil {
		return fmt.Errorf("%s: invalid %s response: %w", s.Name(), method, err)
	}
	return nil
}

func (s *Session) handleRequest(method string, params json.RawMessage) (any, *ResponseError) {
	switch method {
	case "workspace/configuration":
		var request struct {
			Items []struct {
				Section string `json:"section"`
			} `json:"items"`
		}
		_ = json.Unmarshal(params, &request)
		values := make([]any, len(request.Items))
		for i, item := range request.Items {
			values[i] = s.configuration(item.Section)
		}
		return values, nil
	case "workspace/workspaceFolders":
		return s.folders(), nil
	case "workspace/applyEdit":
		var request struct {
			Edit json.RawMessage `json:"edit"`
		}
		_ = json.Unmarshal(params, &request)
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.collecting {
			return map[string]any{"applied": false, "failureReason": "No edit was requested"}, nil
		}
		s.serverEdits = append(s.serverEdits, request.Edit)
		return map[string]any{"applied": true}, nil
	case "client/registerCapability":
		var request struct {
			Registrations []struct {
				Method string `json:"method"`
			} `json:"registrations"`
		}
		_ = json.Unmarshal(params, &request)
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, registration := range request.Registrations {
			s.registered[registration.Method] = true
		}
		return nil, nil
	case "window/showDocument":
		return map[string]any{"success": false}, nil
	case "workspace/diagnostic/refresh":
		s.mu.Lock()
		defer s.mu.Unlock()
		s.outdate()
		return nil, nil
	case "client/unregisterCapability", "window/workDoneProgress/create", "window/showMessageRequest",
		"workspace/semanticTokens/refresh", "workspace/inlayHint/refresh",
		"workspace/codeLens/refresh", "workspace/inlineValue/refresh", "workspace/foldingRange/refresh":
		return nil, nil
	}
	return nil, &ResponseError{Code: codeMethodNotFound, Message: "Unsupported client request"}
}

func (s *Session) handleNotification(method string, params json.RawMessage) {
	switch method {
	case "$/progress":
		var progress struct {
			Token json.RawMessage `json:"token"`
			Value struct {
				Kind string `json:"kind"`
			} `json:"value"`
		}
		if json.Unmarshal(params, &progress) != nil {
			return
		}
		s.mu.Lock()
		switch progress.Value.Kind {
		case "begin":
			s.busy[string(progress.Token)] = true
		case "end":
			delete(s.busy, string(progress.Token))
			s.tick++
			s.analyzed = s.tick
		}
		s.mu.Unlock()
		s.settle(200 * time.Millisecond)
	case "experimental/serverStatus":
		status := struct {
			Quiescent bool `json:"quiescent"`
		}{true}
		if json.Unmarshal(params, &status) != nil {
			return
		}
		s.mu.Lock()
		s.quiescent = status.Quiescent
		s.mu.Unlock()
		s.settle(200 * time.Millisecond)
	case "textDocument/publishDiagnostics":
		s.publish(params)
	}
}

func (s *Session) settle(delay time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if until := time.Now().Add(delay); until.After(s.settled) {
		s.settled = until
	}
	s.wake()
}

func (s *Session) wake() {
	close(s.signal)
	s.signal = make(chan struct{})
}

func (s *Session) wait(ctx context.Context, limit time.Duration, ready func() (bool, time.Duration)) bool {
	deadline := time.Now().Add(limit)
	if end, ok := ctx.Deadline(); ok && end.Before(deadline) {
		deadline = end
	}
	for {
		s.mu.Lock()
		done, delay := ready()
		signal := s.signal
		s.mu.Unlock()
		if done {
			return true
		}
		remaining := time.Until(deadline)
		if remaining <= 0 || s.closed() {
			return false
		}
		if delay <= 0 || delay > remaining {
			delay = remaining
		}
		timer := time.NewTimer(delay)
		select {
		case <-signal:
		case <-timer.C:
		case <-s.conn.done:
		case <-ctx.Done():
			timer.Stop()
			return false
		}
		timer.Stop()
	}
}

func (s *Session) idle() (bool, time.Duration) {
	if len(s.busy) > 0 || !s.quiescent {
		return false, 0
	}
	remaining := time.Until(s.settled)
	return remaining <= 0, remaining
}

func (s *Session) ready(ctx context.Context) bool {
	limit := 30 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		limit = time.Until(deadline) * 6 / 10
	}
	return s.wait(ctx, limit, s.idle)
}

type tail struct {
	mu   sync.Mutex
	data []byte
}

func (t *tail) Write(data []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.data = append(t.data, data...)
	if excess := len(t.data) - 2048; excess > 0 {
		t.data = append([]byte(nil), t.data[excess:]...)
	}
	return len(data), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.ToValidUTF8(strings.TrimSpace(string(t.data)), "")
}
