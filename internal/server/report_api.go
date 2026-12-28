package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support/launcher"
)

var supportExecutable = os.Executable
var submitReport func(context.Context, launcher.Request) (bool, error)

func handleReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body launcher.Request
	if err := json.NewDecoder(io.LimitReader(r.Body, launcher.RequestLimit)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid report"})
		return
	}
	note := strings.TrimSpace(body.Note)
	if utf8.RuneCountInString(note) > logging.ReportNoteLimit {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "note is too long"})
		return
	}
	request := launcher.Request{Note: note, ClientErrors: body.ClientErrors}
	params := map[string]any{"surface": "web", "client_errors": len(body.ClientErrors)}
	cli, err := supportExecutable()
	saved := false
	if err == nil {
		saved, err = launcher.Run(r.Context(), cli, request)
	}
	if err != nil && submitReport != nil {
		params["process_error"] = err.Error()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
		defer cancel()
		saved, err = submitReport(ctx, request)
	}
	if err != nil {
		params["error"] = err.Error()
		logging.Diagnostic("support report failed", params)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	params["saved"] = saved
	logging.Diagnostic("support report accepted", params)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true, "saved": saved})
}

func SetReportSubmitter(submit func(context.Context, launcher.Request) (saved bool, err error)) {
	submitReport = submit
}

func SetSupportExecutableForTest(path string) func() {
	previous := supportExecutable
	supportExecutable = func() (string, error) { return path, nil }
	return func() { supportExecutable = previous }
}
