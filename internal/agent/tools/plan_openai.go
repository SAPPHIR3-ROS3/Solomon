package tools

import "github.com/openai/openai-go/v3"

func PlanningNativeToolParams() []openai.ChatCompletionToolUnionParam {
	return []openai.ChatCompletionToolUnionParam{
		buildPlanOpenAI(),
	}
}
