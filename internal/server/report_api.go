package server

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support/launcher"
)

var supportExecutable = os.Executable

func handleReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body launcher.Request
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid report"})
		return
	}
	note := strings.TrimSpace(body.Note)
	if utf8.RuneCountInString(note) > logging.ReportNoteLimit {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "note is too long"})
		return
	}
	cli, err := supportExecutable()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unable to locate the solomon executable: " + err.Error()})
		return
	}
	if err := launcher.Run(r.Context(), cli, launcher.Request{Note: note, ClientErrors: body.ClientErrors}); err != nil {
		logging.Diagnostic("support report failed", map[string]any{"surface": "web", "error": err.Error()})
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	logging.Diagnostic("support report sent", map[string]any{"surface": "web", "client_errors": len(body.ClientErrors)})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func SetSupportExecutableForTest(path string) func() {
	previous := supportExecutable
	supportExecutable = func() (string, error) { return path, nil }
	return func() { supportExecutable = previous }
}
