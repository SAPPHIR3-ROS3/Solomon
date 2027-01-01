package editor

import (
	"io"

	readline "github.com/chzyer/readline"
	"solomon/internal/agent/runtime/replcomplete"
)

type Host struct {
	RL                     *readline.Instance
	Out                    io.Writer
	InputInterrupt         <-chan struct{}
	CompleteEnv            replcomplete.ReplCompleteEnv
	PromptPrimary          func() string
	PromptContinue         func() string
	ClipboardPasteForStdin func() (tag string, ok bool)
	PastedMedia            func(text string) (tags string, ok bool)
}
