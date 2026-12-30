package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/replcomplete"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/slash"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

func (a *chatAPI) handleProjectSlashCommands(w http.ResponseWriter, r *http.Request, projectID, root string) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	cfg, err := config.LoadOptional()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	descriptions := commands.SlashBuiltinDescriptions(cfg)
	query := strings.ToLower(strings.TrimPrefix(r.URL.Query().Get("query"), "/"))
	result := make([]map[string]string, 0)
	for _, name := range replcomplete.SlashCommandNames(replcomplete.ReplCompleteEnv{Cfg: cfg, ProjHex: projectID, ProjRoot: root}) {
		if !commands.GUISlashAvailable(name) || !strings.HasPrefix(name, query) {
			continue
		}
		description := descriptions[name]
		if description == "" {
			description = "Run installed skill"
		}
		result = append(result, map[string]string{"tag": "/" + name, "description": description})
	}
	writeJSON(w, http.StatusOK, result)
}

var slashANSI = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)

func (a *chatAPI) handleSendSlashCommand(w http.ResponseWriter, r *http.Request, projectID, root, chatID string, sess *chatstore.Session, content, surface, requestID string) {
	regenerateCommand := strings.EqualFold(strings.Fields(content)[0], "/regenerate")
	var provider, model string
	if regenerateCommand {
		provider, model = sess.RegenerationTarget()
	}
	var cfg *config.Root
	var prov *config.Provider
	var err error
	if provider != "" && model != "" {
		cfg, err = config.LoadOptional()
		if err == nil {
			prov = config.ProviderByName(cfg, provider)
			if prov == nil {
				writeAPIError(w, http.StatusBadRequest, fmt.Errorf("the original provider %q is no longer configured", provider))
				return
			}
			cfg.Current.Provider, cfg.Current.Model = provider, model
			config.KeepDefaultModel(cfg)
		}
	} else {
		cfg, prov, err = loadChatConfig(sess)
	}
	if err != nil && !regenerateCommand {
		// Informational commands also work before a model is configured.
		cfg, err = config.LoadOptional()
	}
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, err)
		return
	}
	var saveSettings func(*config.Root) error
	if prov != nil && (regenerateCommand || sess.ModelProvider != "") {
		if saveSettings, err = chatSettingsSaver(cfg); err != nil {
			writeAPIError(w, http.StatusServiceUnavailable, err)
			return
		}
	}
	key := projectID + "\x00" + chatID
	run, ok := a.beginRun(r.Context(), key, requestID)
	if !ok {
		writeAPIError(w, http.StatusConflict, errors.New("chat is already running"))
		return
	}
	// A skill sends the typed line as the visible request of its agent turn.
	skillTurn := slash.RunsSkill(content, projectID, root)
	generateTitle := skillTurn && needsChatTitleGeneration(sess)
	start := map[string]any{"chat": apiChatFromSession(projectID, sess, run)}
	if skillTurn {
		start["user"] = apiMessage{Content: content, ID: fmt.Sprintf("stream-user-%d", time.Now().UnixNano()), Role: "user"}
	}
	run.Emit(apiEvent("chat_start", start))
	go func() {
		defer a.finishRun(key, run)
		rt := agentruntime.NewCommandRuntime(run.ctx, cfg, prov, projectID, root, sess, content, func(rt *agentruntime.Runtime) {
			rt.FileAccess, rt.WebAccess = agentpermissions.ChatAccess(agentpermissions.Active(), sess.FileAccess, sess.WebAccess)
			rt.KeepRuns = true
			rt.ApproveWeb = a.webAccess.Approver(key)
			rt.ApproveUsage = a.webAccess.UsageApprover(key)
			rt.AskSecret = a.secretRequests.Asker(key)
			a.attachBrowser(run.ctx, rt, projectID, chatID)
		})
		defer rt.Close()
		var output bytes.Buffer
		rt.Out = &output
		rt.EventSink = run
		rt.Surface = surface
		run.attachRuntime(rt)
		rt.SaveSettings = saveSettings
		before := len(sess.Messages)
		startedAt := time.Now().UTC()
		discardAnsweredRateLimit(projectID, sess)
		commandErr := rt.RunGUISlash(run.ctx, content)
		// Name a new chat after the skill request once the turn ends, so the title request never competes with it.
		if generateTitle && run.ctx.Err() == nil {
			titleCtx, cancel := context.WithTimeout(run.ctx, chatTitleTimeout)
			if title := rt.FinalizeChatTitle(titleCtx, skillTitleInput(content)); title != "" {
				run.Emit(apiEvent("chat_title", map[string]any{"chatID": chatID, "title": title}))
			}
			cancel()
		}
		text := strings.TrimSpace(slashANSI.ReplaceAllString(output.String(), ""))
		if commandErr != nil {
			text += "\n" + commandErr.Error()
		}
		commandRecorded := false
		for index := before; index < len(sess.Messages); index++ {
			if sess.Messages[index].Role == "user" && sess.Messages[index].Content == content {
				sess.Messages[index].GUIHidden = !skillTurn
				commandRecorded = true
			}
		}
		if !commandRecorded && !regenerateCommand {
			sess.Messages = append(sess.Messages, chatstore.Message{GUIHidden: !skillTurn, Role: "user", Content: content, CreatedAt: time.Now().UTC()})
		}
		if text != "" {
			sess.Messages = append(sess.Messages, chatstore.Message{GUIHidden: true, Role: "assistant", Content: text, CreatedAt: time.Now().UTC()})
		}
		if !regenerateCommand {
			sess.LastUserMessageAt = startedAt
		}
		sess.LastMessageAt = time.Now().UTC()
		if err := chatstore.WriteSession(projectID, sess); err != nil {
			run.Emit(apiEvent("error", map[string]any{"error": err.Error()}))
		}
		if (skillTurn || regenerateCommand) && prov != nil {
			saveRateLimitState(projectID, sess, rateLimitTarget(cfg, rt), commandErr)
		}
		if (skillTurn || regenerateCommand) && commandErr == nil && run.ctx.Err() == nil {
			a.startSuggestion(key, rt.NextPrompt())
		}
		if commandErr == nil {
			for _, notice := range slashCommandNotifications(output.String()) {
				run.Emit(apiEvent("notification", map[string]any{"message": notice["message"], "level": notice["level"]}))
			}
		}
		run.Emit(apiEvent("chat_snapshot", map[string]any{"chat": apiChatFromSession(projectID, sess, nil)}))
		if commandErr != nil {
			run.Emit(apiEvent("error", map[string]any{"error": commandErr.Error()}))
		}
	}()
	a.streamChatRun(w, r, run, 0)
}

// The request after the skill command describes the chat better than the command name.
func skillTitleInput(content string) string {
	content = strings.TrimSpace(content)
	if i := strings.IndexAny(content, " \t\n"); i >= 0 {
		if request := strings.TrimSpace(content[i:]); request != "" {
			return request
		}
	}
	return strings.TrimPrefix(content, "/")
}

// System blocks are already recorded by WriteSystem; only command data belongs in chat.
func slashChatOutput(output string) string {
	text := slashANSI.ReplaceAllString(output, "")
	parts := strings.Split(text, "===SYSTEM===")
	var result strings.Builder
	for index, part := range parts {
		if index%2 == 0 {
			result.WriteString(part)
		}
	}
	return strings.TrimSpace(result.String())
}

// Return command feedback with the HTTP/SSE response, without waiting for log polling.
func slashCommandNotifications(output string) []map[string]string {
	text := slashANSI.ReplaceAllString(output, "")
	notices := make([]map[string]string, 0)
	for index, part := range strings.Split(text, "===SYSTEM===") {
		message := strings.TrimSpace(part)
		if message == "" {
			continue
		}
		// WriteSystem already records enclosed blocks; record plain command output here.
		if index%2 == 0 {
			logging.RecordNotification("system", message)
		}
		notices = append(notices, map[string]string{"level": "system", "message": message})
	}
	return notices
}
