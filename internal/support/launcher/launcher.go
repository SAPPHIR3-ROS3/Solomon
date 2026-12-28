package launcher

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

const RequestLimit = 1 << 20

const SavedMessage = "Anonymous report saved."

const cliTimeout = 90 * time.Second

type Request struct {
	Note         string   `json:"note"`
	ClientErrors []string `json:"clientErrors,omitempty"`
}

func Run(ctx context.Context, cli string, request Request) (saved bool, err error) {
	input, err := json.Marshal(request)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, cliTimeout)
	defer cancel()
	command := childproc.CommandContext(ctx, cli, "support", "--request-stdin")
	command.Stdin = strings.NewReader(string(input))
	hideWindow(command)
	output, err := command.CombinedOutput()
	if err == nil {
		return strings.Contains(string(output), SavedMessage), nil
	}
	detail := strings.TrimSpace(string(output))
	if lines := strings.Split(detail, "\n"); len(lines) > 0 && lines[len(lines)-1] != "" {
		detail = strings.TrimSpace(lines[len(lines)-1])
	}
	if ctx.Err() != nil {
		return false, fmt.Errorf("solomon support did not finish within %s: %s", cliTimeout, detail)
	}
	if detail == "" {
		return false, fmt.Errorf("solomon support failed: %w", err)
	}
	return false, fmt.Errorf("solomon support failed: %s", detail)
}
