package turnloop

import "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"

func loadTurnInstructions(h Host) (string, []llm.ToolDef, bool, error) {
	system, err := h.SystemPrompt(h.Config().ReasoningEffortIsNone())
	if err != nil {
		return "", nil, false, err
	}
	legacy := h.LegacyToolsEnabled()
	if h.LegacyToolsForced() {
		return system, nil, legacy, nil
	}
	tools, err := h.ToolParams()
	if err != nil {
		return "", nil, false, err
	}
	return system, llm.ToolDefsFromOpenAI(tools), legacy, nil
}
