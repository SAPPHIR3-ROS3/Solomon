package server

import (
	"errors"
	"net/http"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
)

func (req *chatPermissionRequest) normalize() error {
	policy := agentpermissions.Active()
	if req.FileAccess != nil {
		level, err := policy.ResolveFileAccess(*req.FileAccess)
		if err != nil {
			return err
		}
		if level == policy.Files {
			level = ""
		}
		req.FileAccess = &level
	}
	if req.WebAccess != nil {
		level, err := policy.ResolveWebAccess(*req.WebAccess)
		if err != nil {
			return err
		}
		if level == policy.Web {
			level = ""
		}
		req.WebAccess = &level
	}
	if req.UsageAccess != nil {
		level, err := policy.ResolveUsage(*req.UsageAccess)
		if err != nil {
			return err
		}
		if level == policy.Usage {
			level = ""
		}
		req.UsageAccess = &level
	}
	return nil
}

func (a *chatAPI) handleChatPermissions(w http.ResponseWriter, r *http.Request, projectID, chatID string) {
	var req chatPermissionRequest
	if err := decodeJSONBody(w, r, &req, 1<<20); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	if req.FileAccess == nil && req.WebAccess == nil && req.UsageAccess == nil {
		writeAPIError(w, http.StatusBadRequest, errors.New("provide a Files, Web or Usage access level"))
		return
	}
	if err := req.normalize(); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	err := chatstore.UpdatePermissions(projectID, chatID, req.FileAccess, req.WebAccess, req.UsageAccess)
	if errors.Is(err, os.ErrNotExist) {
		if _, err = chatstore.ReadSession(projectID, chatID); err == nil {
			err = chatstore.UpdatePermissions(projectID, chatID, req.FileAccess, req.WebAccess, req.UsageAccess)
		}
	}
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, os.ErrNotExist) {
			status = http.StatusNotFound
		}
		writeAPIError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}
