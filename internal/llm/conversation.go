package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

type conversationKey struct{}

func withConversation(ctx context.Context, id string) context.Context {
	if id = logging.ShortID(id); id == "" {
		return ctx
	}
	return context.WithValue(ctx, conversationKey{}, id)
}

func conversationFrom(ctx context.Context) string {
	id, _ := ctx.Value(conversationKey{}).(string)
	return id
}

type SessionStore interface {
	Load(ctx context.Context, conversation string) (string, error)
	Save(ctx context.Context, conversation, session string) error
}

const (
	TurnFinished = "finished"
	TurnStopped  = "stopped"
	TurnFailed   = "failed"
)

func EndTurn(ctx context.Context, err error, conversation string, backends ...CompletionBackend) {
	if conversation = strings.TrimSpace(conversation); conversation == "" {
		return
	}
	reason := TurnFinished
	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		reason = TurnStopped
	} else if err != nil {
		reason = TurnFailed
	}
	for _, backend := range backends {
		if inner := DirectOpenAIBackend(backend); inner != nil && inner.EndTurn != nil {
			inner.EndTurn(conversation, reason)
			return
		}
	}
}

// DirectOpenAIBackend returns the backend below the retries, or nil for another protocol.
func DirectOpenAIBackend(backend CompletionBackend) *OpenAIBackend {
	if resilient, ok := backend.(*ResilientBackend); ok && resilient != nil {
		backend = resilient.Inner
	}
	inner, _ := backend.(*OpenAIBackend)
	return inner
}

const maxTemporarySessions = 32

type temporarySessions struct {
	mu       sync.Mutex
	order    []string
	sessions map[string]string
}

func (t *temporarySessions) Load(_ context.Context, conversation string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.sessions[conversation], nil
}

func (t *temporarySessions) Save(_ context.Context, conversation, session string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.sessions == nil {
		t.sessions = map[string]string{}
	}
	t.order = append(slices.DeleteFunc(t.order, func(id string) bool { return id == conversation }), conversation)
	t.sessions[conversation] = session
	if len(t.order) > maxTemporarySessions {
		delete(t.sessions, t.order[0])
		t.order = t.order[1:]
	}
	return nil
}

func (b *OpenAIBackend) streamWithSession(ctx context.Context, req TurnRequest, contentOut io.Writer, opts StreamOpts) (AssistantTurnResult, error) {
	conversation := strings.TrimSpace(req.CacheKey)
	sessions := b.Sessions
	if req.Ephemeral {
		sessions = &b.temporary
	}
	previous, err := sessions.Load(ctx, conversation)
	if err != nil {
		logging.Diagnostic("Claude session not loaded", map[string]any{"chat": logging.ShortID(conversation), "error": err.Error()})
	}
	params := b.buildParams(req, nil)
	setExtraField(&params, "solomon_session", previous)
	if req.SuggestNext {
		setExtraField(&params, "solomon_suggestions", true)
	}
	var next *string
	opts.OnSession = func(session string) { next = &session }
	result, err := StreamAssistantTurn(ctx, b.Client, params, contentOut, opts)
	if err != nil || next == nil || emptyTurn(result) {
		return result, err
	}
	if err := sessions.Save(context.WithoutCancel(ctx), conversation, *next); err != nil {
		logging.Diagnostic("Claude session not saved", map[string]any{"chat": logging.ShortID(conversation), "error": err.Error()})
	}
	return result, nil
}

func QueueMessage(status QueueStatus) string {
	if status.Position < 1 {
		return "Request admitted"
	}
	names := map[string]string{"cpu": "CPU", "memory": "memory"}
	var busy []string
	for _, reason := range status.Reasons {
		if name := names[reason]; name != "" {
			busy = append(busy, name)
		}
	}
	message := fmt.Sprintf("In queue, position %d", status.Position)
	if len(busy) > 0 {
		message += ": " + strings.Join(busy, " and ") + " above 80%"
	}
	return message
}

func RetryReason(err error) string {
	if err == nil {
		return "request failed"
	}
	if errors.Is(err, errEmptyTurn) {
		return "empty response"
	}
	reason := err.Error()
	if body, _, ok := extractAPIErrorPayload(reason); ok && body.Message != "" {
		reason = body.Message
	}
	reason = strings.Join(strings.Fields(reason), " ")
	if text := []rune(reason); len(text) > 160 {
		reason = string(text[:160]) + "..."
	}
	return reason
}
