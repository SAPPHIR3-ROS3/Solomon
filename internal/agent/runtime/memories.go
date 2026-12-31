package agentruntime

import (
	"context"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
)

func (r *Runtime) relevantMemories(ctx context.Context, line string) []memory.Note {
	notes, err := memory.Relevant(ctx, memory.Scope{Project: r.ProjHex}, line)
	if err != nil {
		logMemoryFailure("recall memories for a message failed", err)
	}
	return notes
}

func (r *Runtime) pinnedMemories() string {
	r.chatPersistMu.Lock()
	defer r.chatPersistMu.Unlock()
	if r.Session == nil {
		return ""
	}
	if r.Session.PinnedMemories == nil {
		notes, err := memory.Pinned(context.Background(), memory.Scope{Project: r.ProjHex})
		if err != nil {
			logMemoryFailure("read memories for the system prompt failed", err)
			return ""
		}
		r.Session.PinnedMemories = notes
	}
	return memory.PinnedSection(r.Session.PinnedMemories)
}

func (r *Runtime) moveMemories(from, to string) {
	if err := memory.RenameChat(context.Background(), r.ProjHex, from, to); err != nil {
		logMemoryFailure("move memories after rename failed", err)
	}
}

func logMemoryFailure(message string, err error) {
	logging.Log(logging.WARNING_LOG_LEVEL, message, logging.LogOptions{Params: map[string]any{"err": err.Error()}})
}
