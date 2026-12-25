package agentruntime

import (
	"context"
	"slices"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
)

func (r *Runtime) withOwnRuns(ctx context.Context, sess *chatstore.SubSession) (context.Context, func()) {
	agent := r.agentIdentity(ctx)
	return context.WithValue(ctx, inboxKey{}, &runs.Inbox{}), func() {
		r.stopOwnRuns(agent)
		runs.Default.Adopt(agent, filelocks.Agent{ID: agent.Ancestors[len(agent.Ancestors)-1], Name: "subagent " + sess.Title, Ancestors: slices.Clone(agent.Ancestors[:len(agent.Ancestors)-1])})
	}
}

func (r *Runtime) deliverNestedCompletions(ctx context.Context, sess *chatstore.SubSession, msgs *[]chatstore.Message, sequence *int, wait bool) (bool, error) {
	messages, err := r.takeCompletions(ctx, r.agentIdentity(ctx), wait)
	if err != nil || len(messages) == 0 {
		return false, err
	}
	for _, message := range messages {
		done := r.completionMessage(message, *msgs, sess.Capabilities)
		done.updateToolResult(*msgs)
		*sequence++
		stampNestedMessageCheckpoint(&done.message, *sequence)
		*msgs = append(*msgs, done.message)
	}
	sess.Messages, sess.LastMessageAt = *msgs, time.Now().UTC()
	if r.EphemeralSession {
		return true, nil
	}
	return true, r.persistSubSession(sess)
}
