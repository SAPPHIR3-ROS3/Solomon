package tools

import (
	"context"
	"github.com/openai/openai-go/v2"
)

func NativeToolParams(mode string) ([]openai.ChatCompletionToolUnionParam, error) {
	return NativeToolParamsWithPermissions(context.Background(), mode)
}

func NativeToolParamsWithPermissions(ctx context.Context, mode string) ([]openai.ChatCompletionToolUnionParam, error) {
	var tools []openai.ChatCompletionToolUnionParam
	switch normalizeMode(mode) {
	case "chat":
		tools = append([]openai.ChatCompletionToolUnionParam{
			fetchWebOpenAI(),
			webSearchOpenAI(),
			deepResearchOpenAI(),
			researchStatusOpenAI(),
			switchModeOpenAI(),
			settingsOpenAI(),
			customizeUIOpenAI(),
		}, append(savedChatsOpenAI(), memoryOpenAI()...)...)
	default:
		tools = []openai.ChatCompletionToolUnionParam{
			searchSkillOpenAI(),
			loadSkillOpenAI(),
			installSkillOpenAI(),
			searchToolsOpenAI(),
			orchestrateOpenAI(PermissionDescription(ctx)),
			subagentOpenAI(),
			listSubAgentsOpenAI(),
			activeRunsOpenAI(),
			runLogsOpenAI(),
			switchModeOpenAI(),
			settingsOpenAI(),
			customizeUIOpenAI(),
		}
	}
	return EnsureUniversalTools(tools), nil
}
