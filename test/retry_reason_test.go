package test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

func TestRetryReasonShowsTheProviderMessage(t *testing.T) {
	err := errors.New(`received error while streaming: {"message":"Claude sidecar is shutting down","code":503}`)
	if got := llm.RetryReason(err); got != "Claude sidecar is shutting down" {
		t.Fatalf("reason=%q", got)
	}
	if got := llm.RetryMessage(1, 6, err, time.Second); got != "API error (Claude sidecar is shutting down), retrying turn 2/6 in 1s..." {
		t.Fatalf("message=%q", got)
	}
	if got := llm.RetryReason(errors.New(strings.Repeat("è", 200))); got != strings.Repeat("è", 160)+"..." {
		t.Fatalf("long reason=%q", got)
	}
}

func TestShortChatIDSurvivesLogRedaction(t *testing.T) {
	id := strings.Repeat("0123456789abcdef", 4)
	if short := logging.ShortID(id); short != "0123456789ab" || logging.RedactReport(short) != short {
		t.Fatalf("short=%q redacted=%q", short, logging.RedactReport(short))
	}
}
