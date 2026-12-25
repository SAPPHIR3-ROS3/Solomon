package server

import (
	"errors"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/slash"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/atmention"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"net/http"
	"os"
	"strings"
	"time"
)

func chatTurnMode(raw string) (string, error) {
	switch strings.TrimSpace(strings.ToLower(raw)) {
	case "", "agent":
		return "agent", nil
	case "chat":
		return "chat", nil
	default:
		return "", fmt.Errorf("mode must be agent or chat")
	}
}

func (a *chatAPI) handleSendChatMessage(w http.ResponseWriter, r *http.Request, projectID, projectRoot, chatID string) {
	var req sendChatRequest
	if err := decodeJSONBody(w, r, &req, maxChatRequestBytes); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	content := strings.TrimSpace(req.Content)
	if content == "" && len(req.Images) == 0 && len(req.Files) == 0 {
		writeAPIError(w, http.StatusBadRequest, errors.New("message is empty"))
		return
	}
	sess, err := chatstore.ReadSession(projectID, chatID)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, os.ErrNotExist) {
			status = http.StatusNotFound
		}
		writeAPIError(w, status, err)
		return
	}
	generateTitle := needsChatTitleGeneration(sess)
	if slash.IsCommand(content) {
		if len(req.Images) != 0 || len(req.Files) != 0 || len(req.Clips) != 0 {
			writeAPIError(w, http.StatusBadRequest, errors.New("send attachments as a message, separately from slash commands"))
			return
		}
		a.handleSendSlashCommand(w, r, projectID, projectRoot, chatID, sess, content, clientSurface(r, req.Surface), req.RequestID)
		return
	}
	policy := agentpermissions.Active()
	policy.Files, policy.Web = agentpermissions.ChatAccess(policy, sess.FileAccess, sess.WebAccess)
	webAccess, err := policy.ResolveWebAccess(req.WebAccess)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	fileAccess, err := policy.ResolveFileAccess(req.FileAccess)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	if level, err := policy.ResolveUsage(sess.UsageAccess); err == nil {
		policy.Usage = level
	}
	usageAccess, err := policy.ResolveUsage(req.UsageAccess)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	mode, err := chatTurnMode(req.Mode)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	titleInput := chatTitleInput(req.Content, len(req.Images) > 0)
	surface := clientSurface(r, req.Surface)
	cfg, prov, err := loadChatRuntimeConfig()
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, err)
		return
	}

	key := projectID + "\x00" + chatID
	run, ok := a.beginRun(r.Context(), key, req.RequestID)
	if !ok {
		writeAPIError(w, http.StatusConflict, errors.New("chat is already running"))
		return
	}

	previousImageFiles := cloneImageFiles(sess.ImageFiles)
	previousImageSeq := sess.ImageSeq
	content, err = a.attachIncomingImages(projectID, sess, content, req.Images)
	if err == nil {
		content, err = attachIncomingFiles(projectID, sess, content, req.Files)
	}
	if err != nil {
		run.cancel()
		a.finishRun(key, run)
		restoreAttachedImages(sess, previousImageFiles, previousImageSeq)
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	sess.TerminalClips = atmention.MergeTerminalClips(sess.TerminalClips, incomingClips(req.Clips))

	startContent, startImages := displayContentAndImages(projectID, sess.ID, content, sess.ImageFiles)
	startUser := apiMessage{
		Content: startContent,
		ID:      fmt.Sprintf("stream-user-%d", time.Now().UnixNano()),
		Images:  startImages,
		Role:    "user",
	}
	run.Emit(apiEvent("chat_start", map[string]any{
		"chat": apiChatFromSession(projectID, sess, run),
		"user": startUser,
	}))

	turn := promptTurn{
		run: run, key: key, projectID: projectID, projectRoot: projectRoot, sess: sess, cfg: cfg, prov: prov,
		content: content, mode: mode, surface: surface, sink: run,
		fileAccess: fileAccess, webAccess: webAccess, usageAccess: usageAccess,
		approveWeb: a.webAccess.Approver(key), approveUsage: a.webAccess.UsageApprover(key),
		keepRuns: true, resumeRateLimit: true,
	}
	if req.UsageAccess == "" && sess.UsageAccess == "" {
		turn.usageAccess = ""
	}
	if generateTitle {
		turn.titleInput = titleInput
	}
	go func() { _ = a.runPromptTurn(turn) }()
	a.streamChatRun(w, r, run, 0)
}
