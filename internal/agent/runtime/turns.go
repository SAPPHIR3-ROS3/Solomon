package agentruntime

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/multiline"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/checkpoint"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/title"
)

func flushWriter(w io.Writer) {
	if f, ok := w.(interface{ Flush() error }); ok {
		_ = f.Flush()
	}
}

func showGenerationStopped(out io.Writer) {
	termcolor.WriteSystem(out, "["+cliMsgGenerationStopped+"]")
	flushWriter(out)
}

func (r *Runtime) onUserMessage(ctx context.Context, line string, fromReadline bool) error {
	return r.onUserMessageWithAPIContent(ctx, line, "", fromReadline)
}

func (r *Runtime) onUserMessageWithAPIContent(ctx context.Context, line string, apiContent string, fromReadline bool) (turnErr error) {
	clean, _ := multiline.ParseMultilineControlRunes(line)
	line = multiline.TrimMessageEdges(clean)
	apiContent = multiline.TrimMessageEdges(apiContent)
	if err := config.SetupError(r.Cfg); err != nil {
		return err
	}
	if r.Prov == nil {
		return fmt.Errorf("config not set up; use /onboard")
	}
	if err := r.ensureReplSessionFileLock(); err != nil {
		return fmt.Errorf("session is locked by another Solomon process: %w", err)
	}
	if r.ReplShellFirst {
		if strings.HasPrefix(line, "!") {
			line = multiline.TrimMessageEdges(strings.TrimPrefix(line, "!"))
			if line == "" {
				return nil
			}
		} else {
			if line == "" {
				return nil
			}
			return r.runUserShellLine(ctx, line)
		}
	} else if strings.HasPrefix(line, "!") {
		cmd := multiline.TrimMessageEdges(strings.TrimPrefix(line, "!"))
		if cmd == "" {
			return nil
		}
		return r.runUserShellLine(ctx, cmd)
	}
	var um chatstore.Message
	var firstUserLine string
	if strings.TrimSpace(apiContent) == "" {
		apiContent = r.expandAtMentions(ctx, line)
	}
	memories := r.relevantMemories(ctx, line)
	r.mutateSession(func(s *chatstore.Session) { chatstore.RepairInterruptedToolCalls(s) })
	r.cutHistory(0)
	r.mutateSession(func(s *chatstore.Session) {
		line = images.CanonicalizeUserLineForStorage(line, s.ImageFiles)
		if !r.EphemeralSession {
			r.markSessionFileCreated()
			if s.ID == "" && len(s.Messages) == 0 {
				s.ID = chatstore.NewPlaceholderChatID(time.Now())
			}
		}
		if r.EphemeralSession && s.Title == "" && len(s.Messages) == 0 {
			tSlug := title.NormalizeSlug(title.FallbackFromWords(line))
			s.Title = tSlug
			s.ID = chatstore.ChatIDHex(tSlug, s.CreatedAt)
			firstUserLine = strings.TrimSpace(line)
		}
		um = appendUserMessage(s, line, apiContent, "", memories)
	})
	if r.RL != nil {
		if err := r.ensureReplSessionFileLock(); err != nil {
			return fmt.Errorf("session is locked by another Solomon process: %w", err)
		}
	}
	if firstUserLine != "" {
		go r.refineEphemeralTitle(ctx, firstUserLine)
	}
	if !r.machineMode() && !fromReadline {
		echoLine := termcolor.ColorizeAtTagsReplInput(termcolor.ColorizeImgTags(line))
		cpPref := checkpoint.FormatLinePrefix(um.CheckpointSeq, um.CheckpointBranchKey)
		youLbl := termcolor.WrapUser("You:")
		fmt.Fprintf(r.Out, "%s%s %s\n", cpPref, youLbl, echoLine)
	}
	if err := r.persistSession(); err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "persist session failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return err
	}
	defer func() {
		var deferTitle bool
		r.mutateSession(func(s *chatstore.Session) {
			deferTitle = !r.EphemeralSession && r.EventSink == nil && chatstore.IsPlaceholderChatID(s.ID)
		})
		if deferTitle {
			// Title generation must not be coupled to the assistant turn context.
			r.scheduleDeferredChatTitleFinalize(context.Background())
		}
	}()
	if !r.machineMode() && r.Cfg.FileChangesEnabled() {
		defer r.printChatFileChanges(um.CheckpointSeq)
	}
	defer func() {
		if err := r.saveTurnFileChanges(um.CheckpointSeq); err != nil && turnErr == nil {
			turnErr = err
		}
	}()
	if err := r.runAgentTurns(ctx); err != nil {
		return err
	}
	if !r.machineMode() {
		fmt.Fprintln(r.Out)
	}
	return nil
}
