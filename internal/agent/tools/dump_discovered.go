package tools

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
)

const discoveredToolsHeader = "Deferred tools already found with searchTools. Call them from orchestrate with their sdk_call; search again only for tools not listed here."

func BuildDiscoveredToolDump(registry chatstore.CapabilityRegistry) string {
	if len(registry.PromptTools) == 0 {
		return ""
	}
	blocks := []string{discoveredToolsHeader}
	for _, name := range slices.Sorted(maps.Keys(registry.PromptTools)) {
		var card map[string]string
		if json.Unmarshal(registry.PromptTools[name], &card) != nil {
			blocks = append(blocks, "name: "+name+"\n"+string(registry.PromptTools[name]))
			continue
		}
		description, _, _ := strings.Cut(card["description"], permissionsPrefix)
		block := fmt.Sprintf("name: %s\ndescription: %s\nsdk_call: %s", name, description, card["sdk_call"])
		for _, field := range []string{"args_type", "parameters", "supported_tools"} {
			if card[field] != "" {
				block += "\n" + field + ": " + card[field]
			}
		}
		blocks = append(blocks, block)
	}
	if guide := readableJSON(registry.PromptSDK); guide != "" {
		blocks = append(blocks, "SDK guide for orchestrate scripts:\n"+guide)
	}
	return strings.Join(blocks, "\n---\n")
}

func readableJSON(raw json.RawMessage) string {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(value) != nil {
		return ""
	}
	return strings.TrimSpace(out.String())
}
