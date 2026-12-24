package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

const chatPinsPanel = "chat-pins"

var chatPinsMu sync.Mutex

func readChatPins(ctx context.Context, home, projectID string) ([]string, error) {
	state, err := database.ReadFolderState(ctx, home, projectID, chatPinsPanel)
	if err != nil || state == nil || state.Expanded == nil {
		return []string{}, err
	}
	return state.Expanded, nil
}

func (a *chatAPI) handleChatPins(w http.ResponseWriter, r *http.Request, projectID string) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var change struct {
		Action string
		ChatID string
		Target string
	}
	if err := decodeJSONBody(w, r, &change, 4096); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	if !safeChatID(change.ChatID) {
		writeAPIError(w, http.StatusBadRequest, errors.New("invalid chat ID"))
		return
	}
	if change.Action == "pin" {
		if _, err := chatstore.ReadSession(projectID, change.ChatID); err != nil {
			writeAPIError(w, http.StatusNotFound, err)
			return
		}
	}
	home, err := paths.SolomonHome()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	chatPinsMu.Lock()
	defer chatPinsMu.Unlock()
	pins, err := readChatPins(r.Context(), home, projectID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	index := slices.Index(pins, change.ChatID)
	switch change.Action {
	case "pin":
		if index < 0 {
			pins = append(pins, change.ChatID)
		}
	case "unpin":
		if index >= 0 {
			pins = slices.Delete(pins, index, index+1)
		}
	case "swap":
		target := slices.Index(pins, change.Target)
		if index < 0 || target < 0 {
			writeAPIError(w, http.StatusConflict, errors.New("both chats must be pinned"))
			return
		}
		pins[index], pins[target] = pins[target], pins[index]
	default:
		writeAPIError(w, http.StatusBadRequest, errors.New("invalid pin action"))
		return
	}
	if err := database.WriteFolderState(r.Context(), home, projectID, chatPinsPanel, database.FolderState{Expanded: pins}); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, pins)
}
