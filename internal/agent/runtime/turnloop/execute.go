package turnloop

import (
	"context"
	"errors"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/toolbatch"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

var errSkippedForMessage = errors.New("not executed: the user sent a new message, which follows")

func turnEnding(h Host) bool {
	host, ok := h.(interface{ TurnEnding() bool })
	return ok && host.TurnEnding()
}

func suggestsNextPrompt(h Host) bool {
	host, ok := h.(interface{ SuggestsNextPrompt() bool })
	return ok && host.SuggestsNextPrompt()
}

func executeTools(ctx context.Context, h Host, invs []tooling.Invocation, native bool) []toolbatch.Result {
	if len(invs) > 1 && native && toolbatch.CanRunConcurrently(invs) {
		// Multiple calls returned in one assistant turn are independent
		// native requests from the model. Start them together, then process
		// their results in model order so transcript/API ordering stays
		// stable. Legacy XML calls retain their historical sequential order.
		return toolbatch.Execute(ctx, invs, h.ExecTool)
	}
	results := make([]toolbatch.Result, len(invs))
	for i := range invs {
		if i > 0 && turnEnding(h) {
			results[i].Err = errSkippedForMessage
			continue
		}
		results[i].Value, results[i].Err = h.ExecTool(ctx, invs[i])
	}
	return results
}
