package tools

import "github.com/openai/openai-go/v2"

func IsUniversalTool(name string) bool {
	return name == "docsRetrieval" || name == "readChat" || name == "searchCompaction"
}

func universalToolParams() []openai.ChatCompletionToolUnionParam {
	return []openai.ChatCompletionToolUnionParam{docsRetrievalOpenAI(), readChatOpenAI(), searchCompactionOpenAI()}
}

func EnsureUniversalTools(tools []openai.ChatCompletionToolUnionParam) []openai.ChatCompletionToolUnionParam {
	universal := universalToolParams()
	out := make([]openai.ChatCompletionToolUnionParam, 0, len(tools)+len(universal))
	for _, tool := range universal {
		for _, existing := range tools {
			if existing.OfFunction != nil && existing.OfFunction.Function.Name == tool.OfFunction.Function.Name {
				tool = existing
				break
			}
		}
		out = append(out, tool)
	}
	for _, tool := range tools {
		if tool.OfFunction == nil || !IsUniversalTool(tool.OfFunction.Function.Name) {
			out = append(out, tool)
		}
	}
	return out
}
