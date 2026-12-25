package agentruntime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/checkpoint"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/checkpoint/staging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

func (r *Runtime) stagingStoreLocked() (*staging.Store, error) {
	if r == nil || r.Session == nil || r.ProjHex == "" || r.Session.ID == "" {
		return nil, nil
	}
	r.chatPersistMu.Lock()
	epoch := len(r.Session.UncompactedRaw)
	r.chatPersistMu.Unlock()
	if r.stagingCache != nil && r.stagingCacheSession == r.Session.ID {
		return r.stagingCache, r.stagingCache.EnterEpoch(epoch)
	}
	dir, err := staging.SessionDir(r.ProjHex, r.Session.ID)
	if err != nil {
		return nil, err
	}
	store, err := staging.Load(dir)
	if err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "checkpoint staging load failed", logging.LogOptions{Params: map[string]any{"dir": dir, "err": err.Error()}})
		return nil, err
	}
	r.stagingCache = store
	r.stagingCacheSession = r.Session.ID
	return store, store.EnterEpoch(epoch)
}

func (r *Runtime) checkpointStageProjAbs(absResolved string) {
	if checkpoint.SkipStagingIfRunningExecutable(absResolved) {
		return
	}
}

func (r *Runtime) checkpointBaseline(path string, content []byte, mode os.FileMode) {
	r.withStaging(path, func(store *staging.Store) error { return store.RecordBaseline(path, content, mode) })
}

func (r *Runtime) checkpointBeforeProjAbs(absResolved string) {
	r.withStaging(absResolved, func(store *staging.Store) error { return store.RecordBefore(absResolved) })
}

func (r *Runtime) withStaging(absResolved string, record func(*staging.Store) error) {
	if r == nil || checkpoint.SkipStagingIfRunningExecutable(absResolved) {
		return
	}
	r.checkpointMu.Lock()
	defer r.checkpointMu.Unlock()
	store, err := r.stagingStoreLocked()
	if err != nil || store == nil {
		if err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "checkpoint staging unavailable", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		}
		return
	}
	_ = record(store)
}

func (r *Runtime) checkpointRecordEditAt(cpSeq int, kind, absPath, renameTo string, content []byte) {
	if r == nil || checkpoint.SkipStagingIfRunningExecutable(absPath) {
		return
	}
	branch := ""
	r.chatPersistMu.Lock()
	if r.Session != nil {
		branch = r.Session.CheckpointBranchSuffix
		if cpSeq == currentCheckpoint {
			cpSeq = max(r.Session.CheckpointLast, 0)
		}
	}
	r.chatPersistMu.Unlock()
	r.checkpointMu.Lock()
	defer r.checkpointMu.Unlock()
	store, err := r.stagingStoreLocked()
	if err != nil || store == nil {
		if err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "checkpoint staging unavailable", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		}
		return
	}
	if err := store.RecordOp(cpSeq, branch, kind, absPath, renameTo, content); err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "checkpoint edit not recorded", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
	}
}

func (r *Runtime) ApplyGotoCheckpoint(id *checkpoint.FullCheckpointID) error {
	if err := r.stopBackgroundRuns(); err != nil {
		return err
	}
	var keep []chatstore.Message
	var branches []chatstore.BranchSegment
	var resolveErr error
	r.mutateSession(func(s *chatstore.Session) {
		keep, branches, resolveErr = checkpoint.ResolveSessionGoto(s, id)
	})
	if resolveErr != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "checkpoint goto failed", logging.LogOptions{Params: map[string]any{"checkpoint": checkpoint.FormatCheckpointTag(id.Seq, id.Suffix), "err": resolveErr.Error()}})
		return resolveErr
	}
	r.restoreWorkspace("goto", checkpoint.NewTimeline(id, keep, branches))
	var truncLen int
	var restoredFromBranch bool
	r.mutateSession(func(s *chatstore.Session) {
		prevLen := len(s.Messages)
		restoredFromBranch = len(keep) > prevLen
		s.Messages = keep
		s.Branches = branches
		s.CheckpointBranchSuffix = checkpoint.NextForkSuffix(s, id.Seq)
		chatstore.FinishSessionLoad(s)
		if restoredFromBranch {
			truncLen = len(keep) - prevLen
		} else if len(keep) < prevLen {
			truncLen = prevLen - len(keep)
		}
	})
	if err := r.redrawTranscript(); err != nil {
		return err
	}
	tag := checkpoint.FormatCheckpointTag(id.Seq, id.Suffix)
	if restoredFromBranch {
		commands.PrintSystemf(r.Out, "goto %s: restored branch (%d messages).", tag, truncLen)
	} else {
		commands.PrintSystemf(r.Out, "goto %s: transcript truncated (%d messages moved to another branch).", tag, truncLen)
	}
	return r.persistSession()
}

func (r *Runtime) ApplyRewindCheckpoint(plan *checkpoint.RewindPlan) error {
	if plan == nil || plan.Target == nil {
		return fmt.Errorf("invalid rewind plan")
	}
	if err := r.stopBackgroundRuns(); err != nil {
		return err
	}
	id := plan.Target
	timeline := checkpoint.NewTimeline(id, plan.Messages, plan.Branches)
	if r.restoreWorkspace("rewind", timeline) {
		r.forgetEdits(func(op staging.Op) bool {
			return timeline.Contains(op.CpSeq, op.Branch) || checkpoint.BranchesContain(plan.Branches, op.CpSeq, op.Branch)
		})
	}
	r.mutateSession(func(s *chatstore.Session) {
		s.Messages = append([]chatstore.Message(nil), plan.Messages...)
		s.Branches = append([]chatstore.BranchSegment(nil), plan.Branches...)
		s.ForkChildCount = checkpoint.PruneForkChildCount(s.ForkChildCount, id.Seq)
		s.CheckpointBranchSuffix = checkpoint.NextForkSuffix(s, id.Seq)
		chatstore.FinishSessionLoad(s)
	})
	if err := r.redrawTranscript(); err != nil {
		return err
	}
	tag := checkpoint.FormatCheckpointTag(id.Seq, id.Suffix)
	commands.PrintSystemf(r.Out, "rewind %s: deleted %d message(s) and %d alternate branch(es) (%d message(s)).", tag, plan.DroppedMsgs, plan.RemovedBranches, plan.RemovedBranchMsgs)
	return r.persistSession()
}

func (r *Runtime) stopBackgroundRuns() error {
	if r.Session == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := errors.Join(StopChatSubagents(ctx, r.ProjHex, r.Session.ID), runs.Default.StopChat(ctx, r.ProjHex, r.Session.ID, runs.Orchestrate))
	if err != nil {
		return fmt.Errorf("background work of this chat did not stop: %w", err)
	}
	r.subagentCompletions.Discard()
	return nil
}

func (r *Runtime) restoreWorkspace(command string, timeline checkpoint.Timeline) bool {
	if r.ProjRoot == "" {
		return false
	}
	r.checkpointMu.Lock()
	defer r.checkpointMu.Unlock()
	store, err := r.stagingStoreLocked()
	if err != nil || store == nil {
		return false
	}
	res, err := store.Restore(timeline.Contains, r.ProjRoot)
	if err != nil {
		commands.PrintSystemf(r.Out, "%s: file restore warning: %v", command, err)
	} else if res.FilesWritten > 0 || res.FilesRemoved > 0 {
		commands.PrintSystemf(r.Out, "%s: restored workspace (%d written, %d removed).", command, res.FilesWritten, res.FilesRemoved)
	}
	for _, w := range res.Warnings {
		commands.PrintSystemf(r.Out, "%s: %s", command, w)
	}
	return err == nil
}

func (r *Runtime) forgetEdits(keep func(staging.Op) bool) {
	r.checkpointMu.Lock()
	defer r.checkpointMu.Unlock()
	store, err := r.stagingStoreLocked()
	if err != nil || store == nil {
		return
	}
	if err := store.Prune(keep); err != nil {
		commands.PrintSystemf(r.Out, "rewind: discarded edits are still recorded: %v", err)
	}
}

func (r *Runtime) redrawTranscript() error {
	if r.HostPersisted {
		return nil
	}
	cmds := r.slashDeps(context.Background())
	if err := commands.Clear(cmds); err != nil {
		return err
	}
	var msgs []chatstore.Message
	r.mutateSession(func(s *chatstore.Session) {
		msgs = append([]chatstore.Message(nil), s.Messages...)
	})
	model := r.Model
	if r.Cfg != nil {
		model = r.Cfg.ModelDisplayName(r.Prov, r.Model)
	}
	commands.WriteLabeledTranscript(r.Out, msgs, model, r.Cfg != nil && r.Cfg.UsageStatsEnabled(), r.widgetScope())
	return nil
}
