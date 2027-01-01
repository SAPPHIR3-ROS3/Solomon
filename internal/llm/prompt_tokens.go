package llm

import (
	"strings"

	"solomon/internal/tokcount"
)

func CountTurnPrompt(req TurnRequest) int64 {
	msgs := messageParams(req.System, req.Messages, req.ImageFiles, true, &VideoInput{countOnly: true})
	tools := openaiToolsFromDefs(req.Tools)
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = tokcount.DefaultModel
	}
	return tokcount.CountOpenAIChatCompletion(msgs, tools, model)
}
