package server

import (
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"net/http"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func handleAgentPermissionReleaseVerification(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := updater.VerifyCurrentSignedRelease(r.Context(), commands.LocalVersionString()); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"verified": false, "reason": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"verified": true})
}

func handleIsolationBackends(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, isolation.Available(r.Context()))
}
