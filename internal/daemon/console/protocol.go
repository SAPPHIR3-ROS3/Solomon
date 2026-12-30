package console

import (
	"fmt"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mediaartifact"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/filechanges"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
)

const Path = "/__solomon/console"

const (
	CommandAdd    = "add"
	CommandRemove = "remove"
	CommandExec   = "exec"
)

const (
	typeStart   = "start"
	typeAnswer  = "answer"
	typeCancel  = "cancel"
	typeOutput  = "output"
	typeAsk     = "ask"
	typeSecret  = "secret"
	typeEvent   = "event"
	typeReport  = "report"
	typeSummary = "summary"
	typeMedia   = "media"
	typeExit    = "exit"
)

type Request struct {
	Command   string   `json:"command"`
	Directory string   `json:"directory"`
	Arguments []string `json:"arguments,omitempty"`
	Exec      *Exec    `json:"exec,omitempty"`
}

type Exec struct {
	Prompt          string               `json:"prompt"`
	Ephemeral       bool                 `json:"ephemeral,omitempty"`
	FailOnToolError bool                 `json:"fail_on_tool_error,omitempty"`
	NoColor         bool                 `json:"no_color,omitempty"`
	Model           string               `json:"model,omitempty"`
	Interactive     bool                 `json:"interactive,omitempty"`
	Secrets         bool                 `json:"secrets,omitempty"`
	Provider        *config.ExecProvider `json:"provider,omitempty"`
	ProviderError   string               `json:"provider_error,omitempty"`
}

type Report struct {
	Meta         cievents.ReportMeta `json:"meta"`
	ExitCode     int                 `json:"exit_code"`
	ExitReason   string              `json:"exit_reason"`
	FinalContent string              `json:"final_content,omitempty"`
	Usage        any                 `json:"usage,omitempty"`
}

type Usage struct {
	Context             int64   `json:"context"`
	User                int64   `json:"user"`
	Reasoning           int64   `json:"reasoning"`
	Response            int64   `json:"response"`
	Total               int64   `json:"total"`
	CachedPrompt        int64   `json:"cached_prompt"`
	CacheCreationPrompt int64   `json:"cache_creation_prompt"`
	OutputTPS           float64 `json:"output_tps"`
	TTFTSeconds         float64 `json:"ttft_seconds"`
	PromptTPS           float64 `json:"prompt_tps"`
	WallSeconds         float64 `json:"wall_seconds"`
	Estimated           bool    `json:"estimated"`
}

type Summary struct {
	Usage   *Usage               `json:"usage,omitempty"`
	Changes []filechanges.Change `json:"changes,omitempty"`
}

type media struct {
	Attachments []images.Attachment        `json:"attachments,omitempty"`
	Descriptors []mediaartifact.Descriptor `json:"descriptors,omitempty"`
}

type message struct {
	Media   *media                 `json:"media,omitempty"`
	Type    string                 `json:"type"`
	Request *Request               `json:"request,omitempty"`
	ID      int                    `json:"id,omitempty"`
	Text    string                 `json:"text,omitempty"`
	End     bool                   `json:"end,omitempty"`
	Event   cievents.Event         `json:"event,omitempty"`
	Secret  *secretrequest.Request `json:"secret,omitempty"`
	Error   string                 `json:"error,omitempty"`
	Report  *Report                `json:"report,omitempty"`
	Summary *Summary               `json:"summary,omitempty"`
	Code    int                    `json:"code,omitempty"`
}

type ExitError struct {
	Code    int
	Message string
}

func (e *ExitError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("the command ended with code %d", e.Code)
	}
	return e.Message
}
