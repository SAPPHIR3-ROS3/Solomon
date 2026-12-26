package server

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/slash"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
)

type turnAccess struct{ file, web, usage string }

func resolveTurnAccess(sess *chatstore.Session, req sendChatRequest) (turnAccess, error) {
	policy := agentpermissions.Active()
	policy.Files, policy.Web = agentpermissions.ChatAccess(policy, sess.FileAccess, sess.WebAccess)
	web, err := policy.ResolveWebAccess(req.WebAccess)
	if err != nil {
		return turnAccess{}, err
	}
	file, err := policy.ResolveFileAccess(req.FileAccess)
	if err != nil {
		return turnAccess{}, err
	}
	if level, err := policy.ResolveUsage(sess.UsageAccess); err == nil {
		policy.Usage = level
	}
	usage, err := policy.ResolveUsage(req.UsageAccess)
	return turnAccess{file: file, web: web, usage: usage}, err
}

func (a turnAccess) allows(requested turnAccess) bool {
	return a.file == requested.file && a.web == requested.web && (a.usage == "" || a.usage == requested.usage)
}

func (r *chatRun) attachRuntime(rt *agentruntime.Runtime) {
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	r.runtime = rt
	r.access = turnAccess{file: rt.FileAccess, web: rt.WebAccess, usage: rt.Usage}
	if r.endFor != "" {
		rt.EndTurnFor(r.endFor)
	}
}

func (r *chatRun) endTurnFor(requestID string) bool {
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	if r.finished || r.ctx.Err() != nil {
		return false
	}
	r.endFor = requestID
	if r.runtime != nil {
		r.runtime.EndTurnFor(requestID)
	}
	return true
}

func (r *chatRun) withdraw(requestID string) bool {
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	ending := requestID != "" && r.endFor == requestID
	if ending {
		r.endFor = ""
	}
	if r.runtime == nil {
		return ending
	}
	return r.runtime.WithdrawUserMessage(requestID) || ending
}

func (r *chatRun) attachedRuntime() (*agentruntime.Runtime, turnAccess) {
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	if r.finished || r.ctx.Err() != nil {
		return nil, turnAccess{}
	}
	return r.runtime, r.access
}

func (a *chatAPI) handlePostMessage(w http.ResponseWriter, r *http.Request, projectID, chatID string) {
	var req sendChatRequest
	if err := decodeJSONBody(w, r, &req, maxChatRequestBytes); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	content := strings.TrimSpace(req.Content)
	if content == "" || chatRequestKey(chatID, req.RequestID) == "" {
		writeAPIError(w, http.StatusBadRequest, errors.New("a message needs text and a request id"))
		return
	}
	if slash.IsCommand(content) || strings.HasPrefix(content, "!") || len(req.Images)+len(req.Files)+len(req.Clips) > 0 {
		writeJSON(w, http.StatusOK, map[string]bool{"accepted": false})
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
	requested, err := resolveTurnAccess(sess, req)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	accepted := false
	if run := a.getRun(projectID + "\x00" + chatID); run != nil {
		rt, access := run.attachedRuntime()
		accepted = rt != nil && access.allows(requested) && rt.PostUserMessage(req.RequestID, content)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"accepted": accepted})
}

func (a *chatAPI) handleWithdrawMessage(w http.ResponseWriter, projectID, chatID, requestID string) {
	withdrawn := false
	if run := a.getRun(projectID + "\x00" + chatID); run != nil {
		withdrawn = run.withdraw(requestID)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"withdrawn": withdrawn})
}

func (a *chatAPI) handleEndTurnForMessage(w http.ResponseWriter, projectID, chatID, requestID string) {
	if chatRequestKey(chatID, requestID) == "" {
		writeAPIError(w, http.StatusBadRequest, errors.New("a request id is needed"))
		return
	}
	run := a.getRun(projectID + "\x00" + chatID)
	writeJSON(w, http.StatusOK, map[string]bool{"accepted": run != nil && run.endTurnFor(requestID)})
}
