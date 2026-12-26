package tools

func AgentDeferredToolNames() []string {
	var names []string
	for _, tool := range deferredCatalog() {
		switch tool.Name {
		case "buildPlan":
			continue
		}
		if isInternalToolName(tool.Name) && !IsUniversalTool(tool.Name) {
			names = append(names, tool.Name)
		}
	}
	return names
}
