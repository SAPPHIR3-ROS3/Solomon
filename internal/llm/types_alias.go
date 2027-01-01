package llm

import "solomon/internal/llm/apitype"

type Protocol = apitype.Protocol

const (
	ProtocolOpenAI    = apitype.ProtocolOpenAI
	ProtocolAnthropic = apitype.ProtocolAnthropic

	FinishReasonStop          = apitype.FinishReasonStop
	FinishReasonToolCalls     = apitype.FinishReasonToolCalls
	FinishReasonLength        = apitype.FinishReasonLength
	FinishReasonContentFilter = apitype.FinishReasonContentFilter
)

type ToolDef = apitype.ToolDef
type TurnRequest = apitype.TurnRequest
type SimpleCompletionRequest = apitype.SimpleCompletionRequest
type AssistantToolCall = apitype.AssistantToolCall
type UsageStats = apitype.UsageStats
type AssistantTurnResult = apitype.AssistantTurnResult
type StreamOpts = apitype.StreamOpts
type QueueStatus = apitype.QueueStatus
type CompletionBackend = apitype.CompletionBackend
