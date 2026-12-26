package agentruntime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/multiline"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/repl"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/replcomplete"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/slash"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/clipboard"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"

	readline "github.com/chzyer/readline"
)

func NewREPLReadline(defaultPrompt string) (*readline.Instance, func(string) (string, error), error) {
	return repl.NewReadline(defaultPrompt)
}

func (r *Runtime) Run(ctx context.Context) error {
	multiline.EnsureCookedTTY()
	multiline.FlushStdin()
	defer multiline.EnsureCookedTTY()
	registerActiveUserSession()
	defer unregisterActiveUserSession()
	defer r.releaseReplSessionFileLock()
	logging.Log(logging.INFO_LOG_LEVEL, "interactive REPL started")
	r.mutateSession(func(s *chatstore.Session) {
		chatstore.FinishSessionLoad(s)
	})
	if err := r.ensureReplSessionFileLock(); err != nil {
		return err
	}
	helperChecked := make(chan struct{})
	go func() {
		defer close(helperChecked)
		_, _ = r.refreshHelperCheck(ctx, false)
	}()
	notice, _ := r.refreshUpdateCheck(ctx, false)
	<-helperChecked
	bannerNotice := notice
	if notice != nil && r.Cfg.AutoUpgradeEnabled() {
		bannerNotice = nil
	}
	repl.PrintWelcomeBanner(r.Out, r.Cfg, r.Model, r.ProjHex, r.ProjRoot, r.ReplShellFirst, r.bannerNotice(bannerNotice))
	if tag, ok := r.tryAutoUpdateInstall(ctx); ok {
		r.exitForUpdateRestart(ctx, fmt.Sprintf("autoupdate: installing %s...", tag), tag)
		return nil
	}
	r.tryAutoHelperUpdate(ctx)
	go func() { r.InitMCP(ctx) }()
	if !config.NeedsOnboard(r.Cfg) {
		commands.PrefetchSlashModelCatalog(ctx, r.Cfg, nil)
		commands.BeginStartupConnectivityCheck(ctx, r.Cfg)
	}
	err := repl.Run(&repl.Loop{
		RL:                     r.RL,
		Out:                    r.Out,
		Ctx:                    ctx,
		InputInterrupt:         commands.ReplStartupInterrupt(),
		PrepareStartupNotice:   func() { commands.PrepareReplStartupNotice(r.Out) },
		TakeStartupNotice:      func() bool { return commands.TakeReplStartupNotice(r.Out) },
		CompleteEnv:            replcomplete.EnvFrom(r),
		FinishSessionLoad:      r.finishReplSessionLoad,
		PromptPrimary:          r.readlinePromptPrimary,
		PromptContinue:         r.readlinePromptContinue,
		HandleSlash:            func(line string) error { return r.handleSlash(ctx, line) },
		SlashDeps:              func() commands.Deps { return r.slashDeps(ctx) },
		OnUserMessage:          func(line string) error { return r.onUserMessage(ctx, line, true) },
		TakeInputInitial:       r.takeReplInputPrefill,
		ClipboardPasteForStdin: r.replClipboardPasteTag,
		PastedMedia:            r.replPastedMediaTags,
		SaveClipboardImage:     r.saveReplClipboardImageTag,
	})
	if errors.Is(err, slash.ErrRestartSolomon) {
		tag := r.takePendingUpdateTag()
		lead := ""
		if tag != "" {
			lead = fmt.Sprintf("Installing %s...", tag)
		}
		r.exitForUpdateRestart(ctx, lead, tag)
		return nil
	}
	return err
}

func (r *Runtime) shutdownForUpdateRestart(leadLine, tag string) {
	_ = r.persistSession()
	if r.RL != nil {
		r.RL.Clean()
		_ = r.RL.Terminal.ExitRawMode()
	}
	multiline.WriteTerminalModeSequences(multiline.BracketedPasteDisable + multiline.MouseReportDisable)
	multiline.EnsureCookedTTY()
	lines := []string{
		"Installing update and restarting in this terminal...",
		updater.InstallFallbackMessage(tag),
	}
	if strings.TrimSpace(leadLine) != "" {
		lines = append([]string{leadLine}, lines...)
	}
	commands.PrintSystem(r.Out, strings.Join(lines, "\n"))
	if r.RL != nil {
		_ = r.RL.Close()
	}
}

func (r *Runtime) finishReplSessionLoad() {
	var repaired bool
	r.mutateSession(func(s *chatstore.Session) {
		repaired = chatstore.FinishSessionLoad(s)
	})
	if repaired {
		_ = r.persistSession()
	}
}

func (r *Runtime) replClipboardPasteTag() (string, bool) {
	if tags, ok := r.replClipboardFileTags(); ok {
		return tags, true
	}
	tag, err := r.saveReplClipboardImageTag()
	if err != nil {
		if r.RL != nil {
			fmt.Fprintf(r.RL.Stderr(), "clipboard image paste failed: %v\n", err)
		}
		return "", false
	}
	return tag, true
}

func (r *Runtime) saveReplClipboardImageTag() (string, error) {
	seq, path, err := r.saveReplClipboardImage()
	if err != nil {
		return "", err
	}
	return llm.ImagePlaceholder(seq, path), nil
}

func (r *Runtime) saveReplClipboardImage() (seq int, path string, err error) {
	if err := clipboard.ImageStatus(); err != nil {
		return 0, "", err
	}
	var chatID string
	r.mutateSession(func(s *chatstore.Session) {
		if s.ID == "" {
			s.ID = chatstore.NewPlaceholderChatID(time.Now())
		}
		chatID = s.ID
	})
	dir, err := paths.ChatImagesDir(r.ProjHex)
	if err != nil {
		return 0, "", fmt.Errorf("cannot open the attachment directory: %w. Check directory permissions and available disk space", err)
	}
	r.mutateSession(func(s *chatstore.Session) {
		seq = s.ImageSeq
	})
	path, err = clipboard.PasteImage(dir, chatID, seq)
	if err != nil {
		return 0, "", err
	}
	r.mutateSession(func(s *chatstore.Session) {
		s.ImageSeq++
		if s.ImageFiles == nil {
			s.ImageFiles = make(map[int]string)
		}
		s.ImageFiles[seq] = path
		s.LastMessageAt = time.Now()
	})
	return seq, path, nil
}
