package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhealth"
)

type ResilientBackend struct {
	Inner         CompletionBackend
	HostKey       string
	Policy        config.APIResiliencePolicy
	Circuits      *CircuitRegistry
	SidecarRevive func(context.Context, error)
	// BeforeRetry prepares network state after backoff, before a new attempt.
	BeforeRetry func()
	Recover     func(ctx context.Context, failure error, hostKey string, repair bool) networkhealth.Diagnosis
	// WaitOnline blocks until the internet returns, for at most limit.
	WaitOnline func(ctx context.Context, limit time.Duration) bool
	// KeepOutput forbids another attempt once part of an answer was delivered.
	KeepOutput bool
}

func NewResilientBackend(inner CompletionBackend, hostKey string, policy config.APIResiliencePolicy, circuits *CircuitRegistry) *ResilientBackend {
	if circuits == nil {
		circuits = defaultCircuits
	}
	return &ResilientBackend{
		Inner:    inner,
		HostKey:  hostKey,
		Policy:   policy,
		Circuits: circuits,
	}
}

func (b *ResilientBackend) Protocol() Protocol {
	if b.Inner == nil {
		return ""
	}
	return b.Inner.Protocol()
}

func (b *ResilientBackend) maxAttempts() int {
	n := b.Policy.MaxRetries
	if n < 1 {
		return 1
	}
	return n
}

func (b *ResilientBackend) limitedPastRetries(err error) bool {
	now := time.Now()
	_, reset, limited := RateLimitDetails(err, now)
	return limited && reset.Sub(now) > time.Duration(b.maxAttempts())*b.Policy.MaxDelay
}

// attemptLimit keeps failures that waste minutes, or that waiting is unlikely
// to solve, to fewer attempts than quick transient ones.
func (b *ResilientBackend) attemptLimit(err error) int {
	limit := b.maxAttempts()
	if b.Policy.SlowRetries > 0 && (slowFailure(err) || errors.Is(err, errEmptyTurn) || localServerDown(err, b.HostKey)) {
		return min(limit, b.Policy.SlowRetries)
	}
	return limit
}

func (b *ResilientBackend) runWithRetry(ctx context.Context, opts StreamOpts, op func(context.Context) error) error {
	repaired := false
	extra := 0
	offlineLeft := b.Policy.OfflineWait
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		attemptCtx, trace := traceAPIAttempt(ctx)
		lastErr := op(attemptCtx)
		trace.duration = time.Since(trace.start)
		if err := ctx.Err(); err != nil {
			return err
		}
		if lastErr == nil {
			b.Circuits.Reset(b.HostKey)
			return nil
		}
		class, status, retryAfter := ClassifyAPIError(lastErr, false)
		if class == ErrorCircuitOpen {
			return lastErr
		}
		if class == ErrorRetryable && b.limitedPastRetries(lastErr) {
			class = ErrorPermanent
		}
		limit := b.attemptLimit(lastErr) + extra
		if class == ErrorRetryable && attempt >= limit && b.Recover != nil {
			diagnosis := b.Recover(ctx, lastErr, b.HostKey, !repaired)
			if err := ctx.Err(); err != nil {
				return err
			}
			if diagnosis.Repaired && !repaired && b.maxAttempts() > 1 {
				repaired = true
				extra++
				if opts.OnRetry != nil {
					opts.OnRetry(attempt, limit+1, lastErr, 0)
				}
				b.prepareRetry()
				continue
			}
			if diagnosis.Found() {
				lastErr = &networkhealth.Error{Err: lastErr, Diagnosis: diagnosis}
			}
			if WaitingForNetwork(lastErr) && b.WaitOnline != nil && offlineLeft > 0 && b.maxAttempts() > 1 {
				if opts.OnRetry != nil {
					opts.OnRetry(attempt, attempt+b.maxAttempts(), lastErr, 0)
				}
				logAPIRetry(b.HostKey, string(b.Protocol()), attempt, limit, status, offlineLeft, lastErr, trace)
				started := time.Now()
				online := b.WaitOnline(ctx, offlineLeft)
				offlineLeft -= time.Since(started)
				if err := ctx.Err(); err != nil {
					return err
				}
				if online {
					extra = attempt
					b.prepareRetry()
					continue
				}
			}
		}
		if class != ErrorRetryable || attempt >= limit {
			if class == ErrorRetryable && !errors.Is(lastErr, errEmptyTurn) {
				b.Circuits.Trip(b.HostKey, b.Policy.CircuitOpen)
				logCircuitTrip(b.HostKey, b.Policy.CircuitOpen)
			}
			logAPIFailure(b.HostKey, string(b.Protocol()), attempt, limit, status, lastErr, trace)
			if attempt <= 1 {
				return lastErr
			}
			return fmt.Errorf("after %d attempt(s): %w", attempt, lastErr)
		}
		if b.SidecarRevive != nil {
			b.SidecarRevive(ctx, lastErr)
		}
		wait := BackoffDelay(b.Policy, attempt, retryAfter)
		if opts.OnRetry != nil {
			opts.OnRetry(attempt, limit, lastErr, wait)
		}
		logAPIRetry(b.HostKey, string(b.Protocol()), attempt, limit, status, wait, lastErr, trace)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		b.prepareRetry()
	}
}

func (b *ResilientBackend) prepareRetry() {
	if b.BeforeRetry != nil {
		b.BeforeRetry()
	}
}

// startAttempt clears what an interrupted attempt left in the writer.
func startAttempt(contentOut io.Writer) {
	if writer, ok := contentOut.(interface{ RestartStream() }); ok {
		writer.RestartStream()
	}
}

func (b *ResilientBackend) attemptError(err error, delivered bool) error {
	if err != nil && delivered && b.KeepOutput {
		return outputSentError{err}
	}
	return err
}

func (b *ResilientBackend) ctxWithReadTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if b.Policy.ReadTimeout <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, b.Policy.ReadTimeout)
}

func (b *ResilientBackend) StreamTurn(ctx context.Context, req TurnRequest, contentOut io.Writer, opts StreamOpts) (AssistantTurnResult, error) {
	var result AssistantTurnResult
	err := b.runWithRetry(withConversation(ctx, req.CacheKey), opts, func(attemptCtx context.Context) error {
		startAttempt(contentOut)
		var reasoningStarted, reasoningEnded time.Time
		delivered := false
		attemptOpts := opts
		attemptOpts.OnDelta = func(channel, text string) {
			delivered = true
			if channel == "content" && strings.TrimSpace(text) != "" && reasoningEnded.IsZero() {
				reasoningEnded = time.Now()
			}
			if reasoningStarted.IsZero() && reasoningEnded.IsZero() && channel == "reasoning" && strings.TrimSpace(text) != "" {
				reasoningStarted = time.Now()
			}
			if opts.OnDelta != nil {
				opts.OnDelta(channel, text)
			}
		}
		var err error
		result, err = b.Inner.StreamTurn(attemptCtx, req, contentOut, attemptOpts)
		if err == nil && !reasoningStarted.IsZero() {
			if reasoningEnded.IsZero() {
				reasoningEnded = time.Now()
			}
			result.Usage.ReasoningStreamSecs = reasoningEnded.Sub(reasoningStarted).Seconds()
		}
		if err == nil && emptyTurn(result) {
			err = errEmptyTurn
		}
		return b.attemptError(err, delivered)
	})
	if errors.Is(err, errEmptyTurn) {
		return result, nil
	}
	return result, err
}

func (b *ResilientBackend) StreamText(ctx context.Context, req SimpleCompletionRequest, contentOut io.Writer, opts StreamOpts) (string, UsageStats, error) {
	var text string
	var usage UsageStats
	err := b.runWithRetry(ctx, opts, func(attemptCtx context.Context) error {
		startAttempt(contentOut)
		delivered := false
		attemptOpts := opts
		attemptOpts.OnDelta = func(channel, text string) {
			delivered = true
			if opts.OnDelta != nil {
				opts.OnDelta(channel, text)
			}
		}
		var err error
		text, usage, err = b.Inner.StreamText(attemptCtx, req, contentOut, attemptOpts)
		return b.attemptError(err, delivered)
	})
	return text, usage, err
}

func (b *ResilientBackend) CompleteText(ctx context.Context, req SimpleCompletionRequest) (string, error) {
	var out string
	cctx, cancel := b.ctxWithReadTimeout(ctx)
	defer cancel()
	opts := StreamOpts{}
	err := b.runWithRetry(cctx, opts, func(attemptCtx context.Context) error {
		var err error
		out, err = b.Inner.CompleteText(attemptCtx, req)
		return err
	})
	return out, err
}

func (b *ResilientBackend) ListModels(ctx context.Context) ([]string, error) {
	var out []string
	cctx, cancel := b.ctxWithReadTimeout(ctx)
	defer cancel()
	opts := StreamOpts{}
	err := b.runWithRetry(cctx, opts, func(attemptCtx context.Context) error {
		var err error
		out, err = b.Inner.ListModels(attemptCtx)
		return err
	})
	return out, err
}
