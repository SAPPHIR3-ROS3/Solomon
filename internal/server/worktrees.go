package server

import (
	"net/http"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

func handleWorktreeDirectory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !terminalOriginAllowed(r) {
		http.Error(w, "request origin is not allowed", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodPatch {
		var request struct {
			Directory string `json:"directory"`
		}
		if err := decodeJSONBody(w, r, &request, 32768); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		directory, err := config.SetWorktreeDirectory("", request.Directory, "")
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"directory": directory})
		return
	}
	directory, err := config.WorktreeDirectory("")
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"directory": directory})
}
