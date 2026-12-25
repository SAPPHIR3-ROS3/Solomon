package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
)

func displaySession(projectID, chatID string) (*chatstore.Session, error) {
	session, err := chatstore.ReadSessionView(projectID, chatID)
	if err != nil || len(session.UncompactedRaw) < 2 || hasEarlierHistory(session.UncompactedRaw) {
		return session, err
	}
	return chatstore.ReadSession(projectID, chatID)
}

func writeChatSnapshot(w http.ResponseWriter, r *http.Request, chat apiChat) {
	body, err := json.Marshal(chat)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	sum := sha256.Sum256(body)
	version := hex.EncodeToString(sum[:12])
	if r.URL.Query().Get("known") == version {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	for _, part := range [][]byte{[]byte(`{"version":"` + version + `",`), body[1:]} {
		if _, err := w.Write(part); err != nil {
			recordResponseError(w, err)
			return
		}
	}
}
