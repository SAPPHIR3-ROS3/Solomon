package chatstore

import (
	"encoding/json"
	"maps"
	"strings"
)

const (
	restoredCapabilitiesPrefix = "[Restored capabilities]\n"
	alreadyShownNote           = "The cards of the tools in already_shown match this query and have not changed. Reuse them, and the SDK guide, from the earlier searchTools results in this conversation or from the Available tools section of the system prompt."
)

type shownTools struct {
	cards map[string]string
	sdk   string
}

func (r *CapabilityRegistry) PinTools() {
	r.PromptTools = maps.Clone(r.DiscoveredTools)
	r.PromptSDK = r.SDK
}

func (r CapabilityRegistry) UnseenSearchResult(payload string, messages []Message) (map[string]any, bool) {
	var result map[string]json.RawMessage
	var tools []json.RawMessage
	if json.Unmarshal([]byte(payload), &result) != nil || json.Unmarshal(result["tools"], &tools) != nil {
		return nil, false
	}
	shown := r.shownTools(messages)
	unseen := make([]json.RawMessage, 0, len(tools))
	repeated := []string{}
	for _, tool := range tools {
		name := toolCardName(tool)
		if name != "" && shown.cards[name] == canonicalJSON(tool) {
			repeated = append(repeated, name)
			continue
		}
		unseen = append(unseen, tool)
	}
	sdkShown := len(result["sdk"]) > 0 && shown.sdk == canonicalJSON(result["sdk"])
	if len(repeated) == 0 && !sdkShown {
		return nil, false
	}
	out := make(map[string]any, len(result)+2)
	for key, value := range result {
		out[key] = value
	}
	out["tools"] = unseen
	out["already_shown"] = repeated
	out["note"] = alreadyShownNote
	if sdkShown {
		delete(out, "sdk")
	}
	return out, true
}

func (r CapabilityRegistry) shownTools(messages []Message) shownTools {
	shown := shownTools{cards: map[string]string{}}
	for name, tool := range r.PromptTools {
		shown.cards[name] = canonicalJSON(tool)
	}
	shown.sdk = canonicalJSON(r.PromptSDK)
	calls := map[string]string{}
	for _, message := range messages {
		for _, call := range message.ToolCalls {
			calls[call.ID] = call.Name
		}
		switch {
		case message.ContextKind == "capabilities":
			shown.addRestored(strings.TrimPrefix(message.Content, restoredCapabilitiesPrefix))
		case message.Role == "tool" && calls[message.ToolCallID] == "searchTools":
			shown.addSearch(ModelToolText(message))
		case message.Role == "user":
			content := message.APIContent
			if content == "" {
				content = message.Content
			}
			if text, ok := strings.CutPrefix(content, legacyResultPrefix); ok {
				shown.addSearch(strings.TrimSuffix(text, ")"))
			}
		}
	}
	return shown
}

func (s *shownTools) addSearch(text string) {
	var result struct {
		Tools []json.RawMessage `json:"tools"`
		SDK   json.RawMessage   `json:"sdk"`
	}
	if json.Unmarshal([]byte(text), &result) == nil {
		s.add(result.Tools, result.SDK)
	}
}

func (s *shownTools) addRestored(text string) {
	var restored CapabilityRegistry
	if json.Unmarshal([]byte(text), &restored) != nil {
		return
	}
	tools := make([]json.RawMessage, 0, len(restored.DiscoveredTools))
	for _, tool := range restored.DiscoveredTools {
		tools = append(tools, tool)
	}
	s.add(tools, restored.SDK)
}

func (s *shownTools) add(tools []json.RawMessage, sdk json.RawMessage) {
	for _, tool := range tools {
		if name := toolCardName(tool); name != "" {
			s.cards[name] = canonicalJSON(tool)
		}
	}
	if len(sdk) > 0 {
		s.sdk = canonicalJSON(sdk)
	}
}

func toolCardName(tool json.RawMessage) string {
	var identity struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(tool, &identity)
	return identity.Name
}

func canonicalJSON(raw json.RawMessage) string {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
