package turnloop

import (
	"context"
	"io"
	"maps"

	"solomon/internal/agent/commands"
	"solomon/internal/llm/images"
)

func awaitVideoSpeech(ctx context.Context, h Host, out io.Writer) error {
	announced := h.MachineMode()
	announce := func() {
		if !announced {
			commands.PrintSystemf(out, "transcribing the attached video")
			announced = true
		}
	}
	for {
		_, files := h.SessionMessagesSnapshot()
		if err := images.AwaitVideoSpeech(ctx, files, announce); err != nil {
			return err
		}
		if _, current := h.SessionMessagesSnapshot(); maps.Equal(files, current) {
			return nil
		}
	}
}
