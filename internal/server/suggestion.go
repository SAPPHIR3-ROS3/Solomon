package server

import (
	"context"
	"net/http"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

const suggestionTimeout = 20 * time.Second

// promptSuggestion is the predicted next message of an idle chat. text is set before done closes.
type promptSuggestion struct {
	cancel context.CancelFunc
	done   chan struct{}
	text   string
}

// startSuggestion must run before the chat run finishes, so a client that sees
// the end of the turn finds the prediction.
func (a *chatAPI) startSuggestion(key string, predict func(context.Context) (string, error)) {
	if predict == nil {
		return
	}
	ctx, cancel := context.WithTimeout(a.daemonCtx, suggestionTimeout)
	current := &promptSuggestion{cancel: cancel, done: make(chan struct{})}
	a.activeMu.Lock()
	a.dropSuggestionLocked(key)
	a.suggestions[key] = current
	a.activeMu.Unlock()
	go func() {
		defer cancel()
		text, err := predict(ctx)
		if err != nil {
			text = ""
			if ctx.Err() == nil {
				logging.Diagnostic("next prompt not predicted", map[string]any{"chat": runChat(key), "error": err.Error()})
			}
		}
		current.text = text
		close(current.done)
		if text == "" {
			a.activeMu.Lock()
			if a.suggestions[key] == current {
				delete(a.suggestions, key)
			}
			a.activeMu.Unlock()
		}
	}()
}

func (a *chatAPI) dropSuggestion(key string) {
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	a.dropSuggestionLocked(key)
}

func (a *chatAPI) dropSuggestionLocked(key string) {
	if current := a.suggestions[key]; current != nil {
		current.cancel()
		delete(a.suggestions, key)
	}
}

func (a *chatAPI) handleChatSuggestion(w http.ResponseWriter, r *http.Request, projectID, chatID string) {
	key := projectID + "\x00" + chatID
	a.activeMu.Lock()
	current := a.suggestions[key]
	a.activeMu.Unlock()
	text := ""
	if current != nil {
		select {
		case <-current.done:
		case <-r.Context().Done():
			return
		}
		a.activeMu.Lock()
		if a.suggestions[key] == current {
			text = current.text
		}
		a.activeMu.Unlock()
	}
	writeJSON(w, http.StatusOK, map[string]string{"suggestion": text})
}
