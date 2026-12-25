package server

import (
	"context"
	"net/http"
	"strings"
	"time"

	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/project"
)

func handleCreateProjectWorktree(w http.ResponseWriter, r *http.Request, projectID, root string) {
	if !terminalOriginAllowed(r) {
		http.Error(w, "request origin is not allowed", http.StatusForbidden)
		return
	}
	var request struct {
		Prompt string `json:"prompt"`
	}
	if err := decodeJSONBody(w, r, &request, 128<<10); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	prompt := strings.TrimSpace(request.Prompt)
	if prompt == "" {
		prompt = "Task with attachments"
	}
	name := prompt
	if cfg, prov, err := loadChatRuntimeConfig(); err == nil {
		rt := agentruntime.NewRuntime(nil, cfg, prov, projectID, root, &chatstore.Session{})
		rt.KeepRuns = true
		defer rt.Close()
		ctx, cancel := context.WithTimeout(r.Context(), chatTitleTimeout)
		generated, err := rt.GenerateWorktreeName(ctx, prompt)
		cancel()
		if err == nil && strings.TrimSpace(generated) != "" {
			name = generated
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	worktree, err := project.CreateWorktree(ctx, projectID, root, name)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, worktree)
}
