package agentruntime

import (
	"context"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/repl"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/slash"
	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secureinput"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func (r *Runtime) promptIO(ctx context.Context) config.PromptIO {
	pio := config.PromptIO{Stdin: os.Stdin, Out: r.Out}
	if r.RL != nil {
		rl := r.RL
		pio.ReadLine = func(prompt string) (string, error) {
			return repl.Prompt(rl, prompt)
		}
		pio.ReadSecret = func(prompt string) (string, error) {
			return secureinput.ReadString(ctx, prompt)
		}
	}
	return pio
}

func (r *Runtime) handleSlash(ctx context.Context, line string) error {
	return slash.Dispatch(r.slashDeps(ctx), line)
}

func (r *Runtime) slashDeps(ctx context.Context) commands.Deps {
	pio := r.promptIO(ctx)
	return commands.Deps{
		Ctx:        ctx,
		Out:        pio.Out,
		Stdin:      pio.Stdin,
		ReadLine:   pio.ReadLine,
		ReadSecret: pio.ReadSecret,
		AnswerSecret: func() {
			r.AnswerSecret(ctx, pio.Out)
		},
		Cfg: r.Cfg,
		SaveCfg: func() error {
			if err := r.saveSettings(); err != nil {
				return err
			}
			commands.InvalidateAndPrefetchSlashModelCatalog(ctx, r.Cfg, r.Out)
			return nil
		},

		ProjHex:  r.ProjHex,
		ProjRoot: r.ProjRoot,

		Session: func() *chatstore.Session { return r.Session },
		SetSession: func(s *chatstore.Session) {
			r.releaseReplSessionFileLock()
			r.chatPersistMu.Lock()
			r.Session = s
			if r.MCP != nil {
				r.MCP.SetRateLimitChat(r.webRateLimitChat())
			}
			r.mainMessagesSynced = false
			r.sessionFileCreated = s != nil && s.ID != ""
			r.chatPersistMu.Unlock()
			if r.RL != nil && (s == nil || s.ID == "") {
				_ = chatstore.RememberTerminalChat(os.Getenv("SOLOMON_TERMINAL_ID"), r.ProjHex, "")
			}
		},
		AcquireSessionFileLock: func() error { return r.ensureReplSessionFileLock() },
		ReleaseSessionFileLock: r.releaseReplSessionFileLock,
		MutateSession:          r.mutateSession,

		SetMode:         func(m string) { r.Mode = m },
		GetMode:         func() string { return r.Mode },
		ControlSubagent: r.controlSubagent,

		ApplyCurrentModel: r.ApplyCurrentModel,
		Model:             func() string { return r.Model },
		Provider:          func() *config.Provider { return r.Prov },

		CompactionThresholdTokens: func() int64 { return r.CompactionThresholdTokens },
		SetCompactionThresholdTokens: func(n int64) {
			r.CompactionThresholdTokens = n
			r.Cfg.CompactionThresholdTokens = n
			if err := r.saveSettings(); err != nil {
				logging.Log(logging.WARNING_LOG_LEVEL, "save config after compaction threshold change failed", logging.LogOptions{Params: map[string]any{"err": err.Error(), "threshold": n}})
			}
		},

		Client:    r.Client,
		Backend:   r.Backend,
		WebSearch: r.WebSearch,

		ResetReadlineHistory: func() {
			if r.RL != nil {
				r.RL.ResetHistory()
			}
		},
		AppendReadlineHistory: func(line string) error {
			if r.RL == nil {
				return nil
			}
			return r.RL.SaveHistory(line)
		},
		PrefillInput: func(s string) {
			r.setReplInputPrefill(s)
		},
		Regenerate:               func() error { return r.regenerate(ctx) },
		BrowseWidget:             func(id string, start int) error { return r.browseWidget(ctx, pio.Out, id, start) },
		SubmitUserMessage:        func(s string) error { return r.onUserMessage(ctx, s, false) },
		SubmitVisibleUserMessage: func(visible, api string) error { return r.onUserMessageWithAPIContent(ctx, visible, api, false) },
		AtIncludeNotifier:        r.atIncludeNotifier,

		PrintWelcomeBanner: func() {
			repl.PrintWelcomeBanner(r.Out, r.Cfg, r.Model, r.ProjHex, r.ProjRoot, r.ReplShellFirst, r.bannerNotice(r.cachedUpdateNotice()))
		},
		CheckForUpdate: func(force bool) (*updater.Notice, error) {
			return r.refreshUpdateCheck(ctx, force)
		},
		CheckForUpgrade: func() (*updater.Notice, error) {
			return r.checkForUpgrade(ctx)
		},
		InstallUpdate: func(tag string) error {
			return r.installUpdate(ctx, tag)
		},
		CheckHelperUpdate:   func() (string, error) { return r.refreshHelperCheck(ctx, true) },
		InstallHelperUpdate: func() error { return r.installHelperUpdate(ctx) },

		ReadTextFile: func(path string) (string, string, error) {
			return agenttools.ReadTextFile(r.toolEnv(tooling.Invocation{}), path)
		},
		PersistSession: r.persistSession,
		NoteUsage:      func(usage llm.UsageStats) { r.noteUsage(usage, false) },

		CheckpointGoto:   r.ApplyGotoCheckpoint,
		CheckpointRewind: r.ApplyRewindCheckpoint,

		GetReplShellFirst: func() bool { return r.ReplShellFirst },
		SetReplShellFirst: func(v bool) { r.ReplShellFirst = v },

		GetEphemeralSession: func() bool { return r.EphemeralSession && !r.HostPersisted },
		SetEphemeralSession: func(v bool) { r.EphemeralSession = v },

		Research: r,
	}
}
