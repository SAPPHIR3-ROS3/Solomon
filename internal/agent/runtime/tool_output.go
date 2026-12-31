package agentruntime

import (
	"encoding/json"
	"slices"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooloutput"
)

func (r *Runtime) applyToolOutput(result any, inv tooling.Invocation, messages []chatstore.Message, capabilities chatstore.CapabilityRegistry) (any, string) {
	if r == nil {
		return result, ""
	}
	meta := tooloutput.Meta{SessionID: r.currentSessionID(), ToolCallID: inv.ToolCallID, ToolName: inv.Name}
	applied := r.ToolOut.Apply(result, meta)
	if inv.Name == "searchTools" {
		return applied, r.unseenSearchResult(result, messages, capabilities)
	}
	if !r.compressesToolOutput() {
		return applied, ""
	}
	return applied, r.ToolOut.Compress(result, meta, chatstore.LastRequest(messages), inv.Args)
}

func (r *Runtime) unseenSearchResult(result any, messages []chatstore.Message, capabilities chatstore.CapabilityRegistry) string {
	payload, err := json.Marshal(result)
	if err != nil {
		return ""
	}
	unseen, ok := capabilities.UnseenSearchResult(string(payload), messages)
	if !ok {
		return ""
	}
	text, err := json.Marshal(unseen)
	if err != nil || !r.ToolOut.Fits(string(text)) {
		return ""
	}
	return string(text)
}

func (r *Runtime) compressesToolOutput() bool {
	return r.ToolOut != nil && (r.Cfg == nil || r.Cfg.ToolOutput.CompressEnabled())
}

func (r *Runtime) visibleContext() ([]chatstore.Message, chatstore.CapabilityRegistry) {
	r.chatPersistMu.Lock()
	defer r.chatPersistMu.Unlock()
	if r.Session == nil {
		return nil, chatstore.CapabilityRegistry{}
	}
	return slices.Clone(r.Session.Messages), r.Session.Capabilities
}

func (r *Runtime) cutHistory(overhead int64) {
	var snapshot []chatstore.Message
	r.mutateSession(func(s *chatstore.Session) { snapshot = append(snapshot, s.Messages...) })
	if r.contextTokens(snapshot, overhead) >= config.NextMessageCompactionTokens(r.CompactionThresholdTokens) {
		return
	}
	level, cut := r.planHistoryCut(snapshot, overhead)
	if len(cut) == 0 {
		return
	}
	r.mutateSession(func(s *chatstore.Session) { tooloutput.ApplyCut(s.Messages, snapshot, cut, level) })
	r.persistSessionOrLog("historyCut")
}

func (r *Runtime) planHistoryCut(messages []chatstore.Message, overhead int64) (int, map[int]string) {
	if !r.compressesToolOutput() {
		return 0, nil
	}
	level := tooloutput.NextCutLevel(messages, r.contextTokens(messages, overhead), r.CompactionThresholdTokens)
	if level == 0 {
		return 0, nil
	}
	return level, r.ToolOut.CutHistory(messages, r.currentSessionID(), level)
}

func (r *Runtime) contextTokens(messages []chatstore.Message, overhead int64) int64 {
	if r.Prov == nil || !r.Prov.IsCursorSub() {
		for i := len(messages) - 1; i >= 0; i-- {
			if messages[i].Role == "assistant" && messages[i].PromptTokens > 0 {
				return messages[i].PromptTokens
			}
		}
	}
	return overhead + chatstore.EstimatePromptContext(messages)
}
