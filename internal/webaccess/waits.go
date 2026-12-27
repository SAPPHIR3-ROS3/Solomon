package webaccess

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

// slowApproval is long enough for a program to report the wait as a network timeout.
const slowApproval = 5 * time.Second

const maxReportedWaits = 5

type waitOutcome int

const (
	waitOpen waitOutcome = iota
	waitAllowed
	waitDenied
	waitEnded
)

type approvalRecord struct {
	action  string
	started time.Time
	waited  time.Duration
	outcome waitOutcome
}

// Waits records the approvals a command needed. The command only sees a slow or
// refused connection, so the tool uses these records to report the reason.
type Waits struct {
	mu      sync.Mutex
	records []*approvalRecord
}

type waitsKey struct{}

func TrackWaits(ctx context.Context) (context.Context, *Waits) {
	waits := &Waits{}
	return context.WithValue(ctx, waitsKey{}, waits), waits
}

func (o waitOutcome) String() string {
	return [...]string{"open", "allowed", "denied", "ended"}[o]
}

// recordWait logs the approval too: without a log, a wait looks like a slow network.
func recordWait(ctx context.Context, req Request, mode string) func(waitOutcome) {
	details := func() map[string]any {
		details := map[string]any{"kind": "web", "mode": mode, "method": req.Method, "background": req.Background}
		if req.Kind != "" {
			details["kind"] = req.Kind
		}
		if req.Tool != "" {
			details["tool"] = req.Tool
		}
		if target, err := url.Parse(req.URL); err == nil && target.Host != "" {
			details["host"] = target.Host
		}
		return details
	}
	logging.Diagnostic("approval requested", details())
	record := &approvalRecord{action: describe(req), started: time.Now()}
	waits, _ := ctx.Value(waitsKey{}).(*Waits)
	if waits == nil {
		waits = &Waits{}
	}
	waits.mu.Lock()
	waits.records = append(waits.records, record)
	waits.mu.Unlock()
	return func(outcome waitOutcome) {
		result := details()
		result["decision"], result["waited_ms"] = outcome.String(), time.Since(record.started).Milliseconds()
		if cause := context.Cause(ctx); outcome == waitEnded && cause != nil {
			result["reason"] = cause.Error()
		}
		logging.Diagnostic("approval finished", result)
		waits.mu.Lock()
		defer waits.mu.Unlock()
		record.outcome, record.waited = outcome, time.Since(record.started)
	}
}

// Report explains the refused, unanswered and slow approvals. Blocked is true
// when at least one request never got through.
func (w *Waits) Report() (note string, blocked bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var lines []string
	seen := map[string]bool{}
	for _, record := range w.records {
		line := ""
		switch record.outcome {
		case waitDenied:
			line, blocked = "the user denied "+record.action, true
		case waitOpen, waitEnded:
			line, blocked = record.action+" was not sent: the user had not answered the approval request yet", true
		case waitAllowed:
			if record.waited >= slowApproval {
				line = fmt.Sprintf("%s waited %s for the user's approval, then was allowed", record.action, record.waited.Round(time.Second))
			}
		}
		if line != "" && !seen[line] {
			seen[line] = true
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return "", false
	}
	if extra := len(lines) - maxReportedWaits; extra > 0 {
		lines = append(lines[:maxReportedWaits], fmt.Sprintf("%d more requests", extra))
	}
	return "Web permission: " + strings.Join(lines, "; ") + ". A program can report this as a timeout or a connection error, but the network is not the cause.", blocked
}

// describe names a request without its query, which can hold signatures and tokens.
func describe(req Request) string {
	if req.Kind == "usage" {
		if req.Tool == "" {
			return "this action"
		}
		return "running " + req.Tool
	}
	target := req.URL
	if parsed, err := url.Parse(req.URL); err == nil {
		parsed.RawQuery, parsed.ForceQuery, parsed.User = "", false, nil
		target = parsed.String()
	}
	return strings.TrimSpace(req.Method + " " + target)
}

func denied(req Request) error {
	if req.Kind == "usage" {
		return fmt.Errorf("%w: the user denied %s (Usage permission). Ask the user before trying again", ErrDenied, describe(req))
	}
	return fmt.Errorf("%w: the user denied %s (Web permission). Ask the user before trying again", ErrDenied, describe(req))
}

func unanswered(req Request, cause error) error {
	return fmt.Errorf("%s stopped while waiting for the user's approval: %w", describe(req), cause)
}
