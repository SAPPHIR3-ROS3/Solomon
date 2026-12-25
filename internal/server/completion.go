package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

const chatCompletionPanel = "chat-completion"

var chatCompletionMu sync.Mutex

type completionMark struct {
	Completed bool      `json:"completed"`
	At        time.Time `json:"at"`
}

func readCompletionMarks(ctx context.Context, home, projectID string) (map[string]completionMark, error) {
	marks, err := database.ReadPanelState[map[string]completionMark](ctx, home, projectID, chatCompletionPanel)
	if err != nil || marks == nil || *marks == nil {
		return map[string]completionMark{}, err
	}
	return *marks, nil
}

func chatCompleted(session *chatstore.Session, marks map[string]completionMark, now time.Time, after time.Duration) bool {
	mark, marked := marks[session.ID]
	if marked && mark.Completed && !sidebarChatSentTime(session).After(mark.At) {
		return true
	}
	if after <= 0 {
		return false
	}
	activity := chatstore.SessionActivityTime(session)
	if marked && !mark.Completed && mark.At.After(activity) {
		activity = mark.At
	}
	return now.Sub(activity) >= after
}

func (a *chatAPI) handleChatCompletion(w http.ResponseWriter, r *http.Request, projectID string) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var change struct {
		ChatID    string
		Completed *bool
	}
	if err := decodeJSONBody(w, r, &change, 4096); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	if !safeChatID(change.ChatID) || change.Completed == nil {
		writeAPIError(w, http.StatusBadRequest, errors.New("a valid chatID and a completed boolean are required"))
		return
	}
	if _, err := chatstore.ReadSession(projectID, change.ChatID); err != nil {
		writeAPIError(w, http.StatusNotFound, err)
		return
	}
	home, err := paths.SolomonHome()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	pins, err := readChatPins(r.Context(), home, projectID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	if *change.Completed && slices.Contains(pins, change.ChatID) {
		writeAPIError(w, http.StatusConflict, errors.New("pinned chats cannot be completed"))
		return
	}
	chatCompletionMu.Lock()
	defer chatCompletionMu.Unlock()
	marks, err := readCompletionMarks(r.Context(), home, projectID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	marks[change.ChatID] = completionMark{Completed: *change.Completed, At: time.Now().UTC()}
	if err := database.WritePanelState(r.Context(), home, projectID, chatCompletionPanel, marks); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"completed": *change.Completed})
}
