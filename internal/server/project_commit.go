package server

import (
	"context"
	"errors"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/gitrun"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"net/http"
	"strings"
	"time"
)

func (a *projectAPI) handleProjectCommit(w http.ResponseWriter, r *http.Request, projectID string) {
	var request struct {
		Message string `json:"message"`
		Hooks   string `json:"hooks"`
	}
	if err := decodeJSONBody(w, r, &request, 1<<20); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	message := strings.TrimSpace(request.Message)
	if message == "" || strings.ContainsRune(message, 0) {
		writeAPIError(w, http.StatusBadRequest, errors.New("a nonempty commit message without NUL characters is required"))
		return
	}
	root, err := registeredProjectRoot(projectID)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, err)
		return
	}
	status, err := gitStatus(root)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	if !status.IsRepo || len(status.Staged) == 0 {
		writeAPIError(w, http.StatusConflict, errors.New("no staged changes to commit"))
		return
	}
	// Do not stage files or pass pathspecs: Git must commit exactly the index,
	// including staged versions of files that also have unstaged edits.
	// Allow hooks/signing time to finish, independently of a client disconnect.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	started := time.Now()
	err = gitrun.Commit(ctx, root, message, request.Hooks)
	logging.ProcessFinished(ctx, nil, "repository.commit", started, err)
	if err != nil {
		if ctx.Err() != nil {
			err = errors.New("commit timed out; check Git history before retrying")
		}
		writeAPIError(w, http.StatusConflict, fmt.Errorf("unable to commit staged changes: %w", err))
		return
	}
	// A later refresh failure must not turn a successful commit into a failed
	// response that could cause the user to submit the commit again.
	writeJSON(w, http.StatusOK, map[string]bool{"committed": true})
}
