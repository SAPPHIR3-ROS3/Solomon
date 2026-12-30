package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon/console"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/prompt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

type oneShotSink struct {
	*console.Session
	run *chatRun
}

func (s oneShotSink) Emit(event cievents.Event) {
	s.run.Emit(event)
	s.Session.Emit(event)
}

// runOneShot answers the prompt of solomon exec.
func (a *chatAPI) runOneShot(session *console.Session, projectID, root string) error {
	request := session.Request.Exec
	if request == nil || strings.TrimSpace(request.Prompt) == "" {
		return cievents.UsageError("the prompt is empty")
	}
	cfg, prov, err := oneShotConfig(request)
	if err != nil {
		return cievents.NewRunError(cievents.ExitConfig, "config", err)
	}
	now := time.Now()
	sess := &chatstore.Session{ID: chatstore.NewPlaceholderChatID(now), CreatedAt: now, LastMessageAt: now, CheckpointLast: -1, CheckpointCP0: true}
	if !config.IsEnvironmentProvider(prov.Name) {
		sess.ModelProvider, sess.ModelID = prov.Name, cfg.Current.Model
	}
	key := projectID + "\x00" + sess.ID
	run, ok := a.beginRun(session.Context(), key, "")
	if !ok {
		return errors.New("the prompt could not start")
	}
	defer context.AfterFunc(session.Context(), run.cancel)()
	turn := promptTurn{
		run: run, key: key, projectID: projectID, projectRoot: root, sess: sess, cfg: cfg, prov: prov,
		content: request.Prompt, surface: prompt.SurfaceMachine, sink: oneShotSink{session, run},
		noColor: request.NoColor, ephemeral: request.Ephemeral, failOnToolError: request.FailOnToolError,
	}
	if request.Interactive {
		policy := agentpermissions.Active()
		turn.surface = prompt.SurfaceTerminal
		turn.fileAccess, turn.webAccess = policy.Files, policy.Web
		turn.approveWeb = a.webAccess.ApproverWithPrompt(key, terminalApproval(session))
		turn.approveUsage = a.webAccess.UsageApproverWithPrompt(key, terminalApproval(session))
		if request.Secrets {
			turn.askSecret = session.ReadSecret
		}
		if !request.Ephemeral {
			turn.titleInput = chatTitleInput(request.Prompt, false)
		}
	}
	if !request.Ephemeral {
		run.Emit(apiEvent("chat_start", map[string]any{
			"chat": apiChatFromSession(projectID, sess, run),
			"user": apiMessage{Content: request.Prompt, ID: fmt.Sprintf("stream-user-%d", now.UnixNano()), Role: "user"},
		}))
	}
	err = a.runPromptTurn(turn)
	if request.Interactive {
		session.Summarize(oneShotSummary(cfg, sess))
	}
	return err
}

func oneShotConfig(request *console.Exec) (*config.Root, *config.Provider, error) {
	saved, err := config.LoadOptional()
	if err != nil {
		return nil, nil, err
	}
	err = config.UseSurface(saved, config.SurfaceExec)
	if errors.Is(err, config.ErrSurfaceProvider) {
		switch {
		case request.Model != "":
			err = nil
		case !request.Interactive && request.Provider != nil:
			saved, err = nil, nil
		default:
			err = fmt.Errorf("%w; pass --model or update surfaces/exec.toml", err)
		}
	}
	if err == nil && request.Model != "" {
		err = config.SelectSessionModel(saved, request.Model)
	}
	if err != nil {
		return nil, nil, err
	}
	if request.Interactive {
		return runtimeProvider(saved)
	}
	return config.ExecConfig(saved, func() (*config.ExecProvider, error) {
		if request.Provider == nil {
			return nil, errors.New(request.ProviderError)
		}
		return request.Provider, nil
	})
}

func oneShotSummary(cfg *config.Root, sess *chatstore.Session) console.Summary {
	var summary console.Summary
	if cfg.FileChangesEnabled() {
		summary.Changes = agentruntime.TurnFileChanges(sess, sess.FileChangesTurn)
	}
	if cfg.UsageStatsEnabled() {
		var usage console.Usage
		var ok bool
		usage.Context, usage.User, usage.Reasoning, usage.Response, usage.Total, usage.CachedPrompt, usage.CacheCreationPrompt,
			usage.OutputTPS, usage.TTFTSeconds, usage.PromptTPS, usage.WallSeconds, usage.Estimated, ok = chatstore.StoredUsageLineForTurnRange(sess.Messages, 0, len(sess.Messages))
		if ok {
			summary.Usage = &usage
		}
	}
	return summary
}

type approvalChoice struct{ word, action, label string }

func approvalChoices(pending webaccess.Pending) []approvalChoice {
	once := approvalChoice{"yes", "once", "allow once"}
	switch {
	case pending.AllChats && pending.Reusable:
		return []approvalChoice{once, {"chat", "all-chats-here", "allow for this chat"}, {"always", "all-chats", "always allow"}}
	case pending.Mode == "ask-new-links" && pending.Reusable:
		return []approvalChoice{{"yes", "link", "allow this URL"}}
	}
	return []approvalChoice{once}
}

func terminalApproval(session *console.Session) func(context.Context, webaccess.Pending) (string, error) {
	return func(ctx context.Context, pending webaccess.Pending) (string, error) {
		subject := pending.Summary
		if pending.Kind != "usage" {
			subject = strings.TrimSpace(pending.Method + " " + pending.URL)
		}
		if pending.Host {
			subject += "\n(runs on the host, outside the sandbox)"
		}
		choices := approvalChoices(pending)
		words := make([]string, 0, len(choices)+1)
		for _, choice := range choices {
			words = append(words, fmt.Sprintf("%s = %s", choice.word, choice.label))
		}
		fmt.Fprintf(session, "\n%s\n%s\n[%s, no = deny] ", pending.Intent, subject, strings.Join(words, ", "))
		answer, err := session.ReadLine(ctx)
		if errors.Is(err, io.EOF) {
			return "deny", nil
		}
		if err != nil {
			return "", err
		}
		answer = strings.ToLower(strings.TrimSpace(answer))
		for _, choice := range choices {
			if answer == choice.word {
				return choice.action, nil
			}
		}
		return "deny", nil
	}
}
