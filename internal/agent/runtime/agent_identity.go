package agentruntime

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

type agentIdentityKey struct{}

func (r *Runtime) agentIdentity(ctx context.Context) filelocks.Agent {
	if agent, ok := ctx.Value(agentIdentityKey{}).(filelocks.Agent); ok {
		return agent
	}
	name := ""
	r.chatPersistMu.Lock()
	if r.Session != nil {
		name = strings.TrimSpace(r.Session.Title)
	}
	r.chatPersistMu.Unlock()
	if name == "" {
		name = "untitled chat"
	}
	return filelocks.Agent{ID: fmt.Sprintf("chat-%d-%p", os.Getpid(), r), Name: name}
}

func (r *Runtime) withSubagentIdentity(ctx context.Context, sess *chatstore.SubSession) (context.Context, func()) {
	parent := r.agentIdentity(ctx)
	agent := filelocks.Agent{
		ID:        "subagent-" + sess.ID,
		Name:      "subagent " + sess.Title,
		Ancestors: append(slices.Clone(parent.Ancestors), parent.ID),
	}
	return context.WithValue(ctx, agentIdentityKey{}, agent), func() { releaseFileLocks(agent) }
}

func releaseFileLocks(agent filelocks.Agent) {
	if _, err := filelocks.Release(agent, nil); err != nil {
		logging.Diagnostic("file lock release failed", map[string]any{"error": err.Error()})
	}
}
