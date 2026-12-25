package bridge

import (
	"crypto/rand"
	"encoding/json"
	"maps"
	"slices"
	"sync"
)

type message struct {
	id      string
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

// tracker remembers what a new daemon must know to continue the conversation
// with the editor.
type tracker struct {
	writing    sync.Mutex
	mu         sync.Mutex
	initialize json.RawMessage
	sessions   map[string]json.RawMessage
	requests   map[string]message
	resuming   map[string]chan struct{}
}

func newTracker() *tracker {
	return &tracker{sessions: map[string]json.RawMessage{}, requests: map[string]message{}, resuming: map[string]chan struct{}{}}
}

func sessionID(params json.RawMessage) string {
	var session struct {
		ID string `json:"sessionId"`
	}
	_ = json.Unmarshal(params, &session)
	return session.ID
}

// sent records a message of the editor and returns the ID to answer, if any.
func (t *tracker) sent(raw []byte) json.RawMessage {
	var request message
	if json.Unmarshal(raw, &request) != nil || request.Method == "" || len(request.ID) == 0 {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.requests[string(request.ID)] = request
	return request.ID
}

func (t *tracker) forget(id json.RawMessage) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, waiting := t.requests[string(id)]
	delete(t.requests, string(id))
	return waiting
}

// received reports whether the editor must see a message of the daemon.
func (t *tracker) received(raw []byte) bool {
	var answer message
	if json.Unmarshal(raw, &answer) != nil || answer.Method != "" {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	var name string
	if json.Unmarshal(answer.ID, &name) == nil {
		if resumed := t.resuming[name]; resumed != nil {
			delete(t.resuming, name)
			close(resumed)
			return false
		}
	}
	request, known := t.requests[string(answer.ID)]
	delete(t.requests, string(answer.ID))
	if !known || len(answer.Error) != 0 {
		return true
	}
	switch request.Method {
	case "initialize":
		t.initialize = request.Params
	case "session/new":
		t.open(sessionID(answer.Result), request.Params)
	case "session/load", "session/resume":
		t.open(sessionID(request.Params), request.Params)
	case "session/close", "session/delete":
		delete(t.sessions, sessionID(request.Params))
	}
	return true
}

func (t *tracker) open(id string, params json.RawMessage) {
	fields := map[string]json.RawMessage{}
	if id == "" || json.Unmarshal(params, &fields) != nil {
		return
	}
	fields["sessionId"], _ = json.Marshal(id)
	t.sessions[id], _ = json.Marshal(fields)
}

// abandon returns the requests that the daemon will not answer any more.
func (t *tracker) abandon() []json.RawMessage {
	t.mu.Lock()
	defer t.mu.Unlock()
	ids := make([]json.RawMessage, 0, len(t.requests))
	for _, request := range t.requests {
		ids = append(ids, request.ID)
	}
	clear(t.requests)
	clear(t.resuming)
	return ids
}

func (t *tracker) resume() []message {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.initialize == nil {
		return nil
	}
	messages := []message{resumption("initialize", t.initialize)}
	for _, id := range slices.Sorted(maps.Keys(t.sessions)) {
		messages = append(messages, resumption("session/resume", t.sessions[id]))
	}
	return messages
}

func resumption(method string, params json.RawMessage) message {
	id := "solomon-resume-" + rand.Text()
	encoded, _ := json.Marshal(id)
	return message{id: id, JSONRPC: "2.0", ID: encoded, Method: method, Params: params}
}

func (t *tracker) expect(id string) <-chan struct{} {
	answered := make(chan struct{})
	t.mu.Lock()
	t.resuming[id] = answered
	t.mu.Unlock()
	return answered
}
