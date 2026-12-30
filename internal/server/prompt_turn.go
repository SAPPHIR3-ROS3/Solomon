package server

import (
	"context"
	"fmt"
	"io"
	"net/http/httptrace"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

type promptTurn struct {
	run             *chatRun
	key             string
	projectID       string
	projectRoot     string
	sess            *chatstore.Session
	cfg             *config.Root
	prov            *config.Provider
	content         string
	titleInput      string
	mode            string
	surface         string
	sink            cievents.Sink
	fileAccess      string
	webAccess       string
	usageAccess     string
	approveWeb      webaccess.Approver
	approveUsage    usage.Approver
	askSecret       secretrequest.Asker
	keepRuns        bool
	ephemeral       bool
	noColor         bool
	failOnToolError bool
	resumeRateLimit bool
}

// runPromptTurn answers one prompt. It is the only place where the daemon
// starts a model turn for a new message, whichever surface sent it.
func (a *chatAPI) runPromptTurn(turn promptTurn) error {
	run, chatID := turn.run, turn.sess.ID
	rt := agentruntime.NewRuntime(nil, turn.cfg, turn.prov, turn.projectID, turn.projectRoot, turn.sess)
	rt.ActiveServerSettings = a.ActiveServerSettings
	rt.KeepRuns = turn.keepRuns
	rt.EphemeralSession = turn.ephemeral
	rt.NoColor = turn.noColor
	rt.FailOnToolError = turn.failOnToolError
	if turn.mode != "" {
		rt.Mode = turn.mode
	}
	rt.FileAccess = turn.fileAccess
	rt.WebAccess, rt.ApproveWeb = turn.webAccess, turn.approveWeb
	rt.Usage, rt.ApproveUsage = turn.usageAccess, turn.approveUsage
	rt.AskSecret = turn.askSecret
	rt.Out = io.Discard
	rt.EventSink = turn.sink
	rt.Surface = turn.surface
	run.attachRuntime(rt)
	a.attachBrowser(run.ctx, rt, turn.projectID, chatID)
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
	if turn.titleInput != "" {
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
			if title := rt.FinalizeChatTitle(titleCtx, turn.titleInput); title != "" {
				run.Emit(apiEvent("chat_title", map[string]any{
					"chatID": chatID,
					"title":  title,
				}))
			}
		}()
	} else {
		close(titleDone)
	}

	if turn.resumeRateLimit {
		discardAnsweredRateLimit(turn.projectID, turn.sess)
	}
	promptErr := rt.RunPromptOnce(assistantCtx, turn.content)
	if promptErr != nil {
		logging.Diagnostic("chat prompt failed", map[string]any{"error_type": fmt.Sprintf("%T", promptErr), "canceled": assistantCtx.Err() != nil})
	}
	close(assistantDone)
	<-titleDone
	if promptErr == nil && run.ctx.Err() == nil {
		a.startSuggestion(turn.key, rt.NextPrompt())
	}
	_ = rt.Close()
	if latest, readErr := chatstore.ReadSession(turn.projectID, chatID); readErr == nil {
		if turn.resumeRateLimit {
			saveRateLimitState(turn.projectID, latest, rateLimitTarget(turn.cfg, rt), promptErr)
		}
		run.Emit(apiEvent("chat_snapshot", map[string]any{
			"chat": apiChatFromSession(turn.projectID, latest, nil),
		}))
	}
	a.finishRun(turn.key, run)
	return promptErr
}
