package server

import (
	"context"
	"errors"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/slash"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/atmention"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"io"
	"net/http"
	"net/http/httptrace"
	"os"
	"strings"
	"sync"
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

	go func() {
		rt := agentruntime.NewRuntime(nil, cfg, prov, projectID, projectRoot, sess)
		rt.ActiveServerSettings = a.ActiveServerSettings
		rt.KeepRuns = true
		rt.Mode = mode
		rt.FileAccess = fileAccess
		rt.WebAccess, rt.ApproveWeb = webAccess, a.webAccess.Approver(key)
		rt.Usage, rt.ApproveUsage = usageAccess, a.webAccess.UsageApprover(key)
		if req.UsageAccess == "" && sess.UsageAccess == "" {
			rt.Usage = ""
		}
		rt.Out = io.Discard
		rt.EventSink = run
		rt.Surface = surface
		a.attachBrowser(run.ctx, rt, projectID, chatID)
		rt.InitMCP(run.ctx)

		// Start title generation only after the assistant request is on the
		// wire. This keeps the two requests concurrent without allowing the
		// title request to consume the assistant's first provider response.
		assistantRequestWritten := make(chan struct{})
		var assistantRequestWrittenOnce sync.Once
		assistantCtx := httptrace.WithClientTrace(run.ctx, &httptrace.ClientTrace{
			WroteRequest: func(info httptrace.WroteRequestInfo) {
				if info.Err != nil {
					return
				}
				assistantRequestWrittenOnce.Do(func() { close(assistantRequestWritten) })
			},
		})
		assistantDone := make(chan struct{})
		titleDone := make(chan struct{})
		if generateTitle {
			go func() {
				defer close(titleDone)
				select {
				case <-assistantRequestWritten:
				case <-assistantDone:
				case <-run.ctx.Done():
					return
				}
				titleCtx, cancel := context.WithTimeout(run.ctx, chatTitleTimeout)
				defer cancel()
				if title := rt.FinalizeChatTitle(titleCtx, titleInput); title != "" {
					run.Emit(apiEvent("chat_title", map[string]any{
						"chatID": chatID,
						"title":  title,
					}))
				}
			}()
		} else {
			close(titleDone)
		}

		promptErr := rt.RunPromptOnce(assistantCtx, content)
		if promptErr != nil {
			logging.Diagnostic("chat prompt failed", map[string]any{"error_type": fmt.Sprintf("%T", promptErr), "canceled": assistantCtx.Err() != nil})
		}
		close(assistantDone)
		<-titleDone
		_ = rt.Close()
		if latest, readErr := chatstore.ReadSession(projectID, chatID); readErr == nil {
			saveRateLimitState(projectID, latest, rateLimitTarget(cfg, rt), promptErr)
			run.Emit(apiEvent("chat_snapshot", map[string]any{
				"chat": apiChatFromSession(projectID, latest, nil),
			}))
		}
		a.finishRun(key, run)
	}()
	a.streamChatRun(w, r, run, 0)
}
