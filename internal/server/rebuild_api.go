package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sourcebuild"
)

// The daemon launches source rebuilds so that the detached coordinator never
// belongs to a PTY, a chat tool or a sandbox that the installation stops.
var launchSourceRebuild = sourcebuild.Launch

const (
	rebuildLogLines    = 40
	rebuildHistoryRows = 10
)

func handleSourceRebuild(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		status, err := sourcebuild.StatusWithLog(rebuildLogLines, rebuildHistoryRows)
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, status)
	case http.MethodPost:
		if !terminalOriginAllowed(r) {
			writeAPIError(w, http.StatusForbidden, errors.New("request origin is not allowed"))
			return
		}
		var request struct {
			Directory string `json:"directory"`
			WaitIdle  *bool  `json:"wait_idle"`
			Trigger   string `json:"trigger"`
		}
		if err := decodeJSONBody(w, r, &request, 4096); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		directory := strings.TrimSpace(request.Directory)
		if directory == "" {
			previous, err := sourcebuild.LoadStatus()
			if err != nil {
				writeAPIError(w, http.StatusInternalServerError, err)
				return
			}
			directory = previous.Root
		}
		if directory == "" {
			writeAPIError(w, http.StatusBadRequest, errors.New("choose the Solomon source checkout to rebuild from"))
			return
		}
		root, err := sourcebuild.FindRoot(directory)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		waitIdle := request.WaitIdle == nil || *request.WaitIdle
		status, err := launchSourceRebuild(sourcebuild.Options{Root: root, WaitIdle: waitIdle, Trigger: request.Trigger})
		if errors.Is(err, sourcebuild.ErrRunning) {
			writeJSON(w, http.StatusConflict, status)
			return
		}
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusAccepted, status)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}
