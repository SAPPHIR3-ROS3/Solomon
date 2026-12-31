package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/capture"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/meaning"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func guiSettingsHandler(updateSettingsChanged func()) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		handleGUISettings(w, r, updateSettingsChanged)
	}
}

func handleGUISettings(w http.ResponseWriter, r *http.Request, updateSettingsChanged func()) {
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		gui, err := config.ReadGUISettings()
		if err != nil {
			writeAPIError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, gui)
	case http.MethodPatch:
		var request config.GUISettingsPatch
		if err := decodeJSONBody(w, r, &request, 4096); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		if err := request.Validate(); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		if _, ok := request.Advanced["sandbox.environment"]; ok && !interfaceRequest(r) {
			writeAPIError(w, http.StatusForbidden, errors.New("sandbox variables can only be changed from the Solomon interface"))
			return
		}
		gui, err := config.UpdateGUIPreferences(request)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, config.ErrInvalidServerDevelopment) {
				status = http.StatusBadRequest
			}
			writeAPIError(w, status, err)
			return
		}
		if raw, ok := request.Advanced["install_layout"]; ok {
			var layout string
			_ = json.Unmarshal(raw, &layout)
			go func() {
				if err := updater.SwitchToLayout(context.Background(), layout, commands.LocalVersionString()); err != nil {
					logging.Log(logging.WARNING_LOG_LEVEL, "install layout switch failed", logging.LogOptions{Params: map[string]any{"layout": layout, "err": err.Error()}})
				}
			}()
		}
		for _, key := range []string{"update_channel", "autoupdate", "autoupgrade"} {
			if _, ok := request.Advanced[key]; ok {
				updateSettingsChanged()
				break
			}
		}
		for key := range request.Advanced {
			if strings.HasPrefix(key, "memory.") {
				capture.Wake()
				meaning.Wake()
			}
		}
		writeJSON(w, http.StatusOK, gui)
	default:
		w.Header().Set("Allow", "GET, PATCH")
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}
