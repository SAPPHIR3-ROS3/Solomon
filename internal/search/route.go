package search

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/weblimit"
)

type MCPAdapterServer struct {
	ServerName string
	Adapter    string
}

type RouterError struct {
	Kind     string
	Attempts []BackendAttempt
	Err      error
}

func (e *RouterError) Error() string {
	kind := "web search"
	if e != nil && e.Kind != "" {
		kind = e.Kind
	}
	if e == nil || e.Err == nil {
		return kind + " backends failed"
	}
	return kind + " backends failed: " + e.Err.Error()
}

func (e *RouterError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

type Backends[T comparable] struct {
	BalancePlanner
	Adapters     map[string]T
	Availability map[string]func(context.Context) error
}

func NewBackends[T comparable](kind string, adapters map[string]T, fallback T, store BalanceStore, now func() time.Time) Backends[T] {
	var zero T
	normalized := make(map[string]T, len(adapters)+1)
	for name, adapter := range adapters {
		if name = strings.TrimSpace(strings.ToLower(name)); name != "" && adapter != zero {
			normalized[name] = adapter
		}
	}
	if fallback != zero {
		normalized[CloakAdapterName] = fallback
	}
	names := make([]string, 0, len(normalized))
	for name := range normalized {
		names = append(names, name)
	}
	return Backends[T]{BalancePlanner: NewBalancePlanner(kind, names, store, now), Adapters: normalized}
}

func BuildMCPBackends[T any](kind string, caller any, servers []MCPAdapterServer, build func(adapter, server string) (T, bool, error)) (map[string]T, map[string]func(context.Context) error, error) {
	availability := make(map[string]func(context.Context) error)
	adapters := make(map[string]T)
	seenServers := make(map[string]bool)
	label := strings.ReplaceAll(kind, " ", "-")
	for _, spec := range servers {
		serverName := strings.TrimSpace(spec.ServerName)
		adapterName := strings.TrimSpace(strings.ToLower(spec.Adapter))
		if serverName == "" || adapterName == "" {
			continue
		}
		params := logging.LogOptions{Params: map[string]any{"server": serverName, "adapter": adapterName}}
		if seenServers[serverName] {
			logging.Log(logging.WARNING_LOG_LEVEL, "duplicate internal "+label+" MCP server ignored", params)
			continue
		}
		seenServers[serverName] = true
		if _, exists := adapters[adapterName]; exists {
			logging.Log(logging.WARNING_LOG_LEVEL, "duplicate internal "+label+" adapter ignored", params)
			continue
		}
		if adapterName == CloakAdapterName {
			logging.Log(logging.INFO_LOG_LEVEL, "legacy Cloak MCP "+label+" adapter ignored; use the native fallback", params)
			continue
		}
		adapter, known, err := build(adapterName, serverName)
		if err != nil {
			return nil, nil, err
		}
		if !known {
			logging.Log(logging.WARNING_LOG_LEVEL, "unknown internal "+label+" adapter", params)
			continue
		}
		adapters[adapterName] = adapter
		if checker, ok := caller.(weblimit.MCPAvailability); ok {
			availability[adapterName] = func(ctx context.Context) error {
				return checker.CheckInternalRateLimit(ctx, serverName)
			}
		}
	}
	return adapters, availability, nil
}

type RouteSpec[T comparable, R any] struct {
	Kind          string
	LogKey        string
	LogValue      string
	Empty         error
	Call          func(context.Context, T) (R, error)
	Validate      func(R) error
	RecordFailure func(backend string, adapter T, err error)
	Finish        func(result R, backend string, fallback bool, attempts []BackendAttempt) (R, string)
}

func Route[T comparable, R any](ctx context.Context, b *Backends[T], spec RouteSpec[T, R]) (R, error) {
	var zero R
	if len(b.Adapters) == 0 {
		return zero, errors.New(spec.Kind + " router has no configured adapters")
	}
	errs := make([]error, 0, len(b.Adapters))
	attempts := make([]BackendAttempt, 0, len(b.Adapters))
	logParams := func(backend string, extra map[string]any) logging.LogOptions {
		extra["backend"], extra[spec.LogKey] = backend, spec.LogValue
		return logging.LogOptions{Params: extra}
	}
	recordBlocked := func(backend string, blocked error) {
		errs = append(errs, fmt.Errorf("%s: %w", backend, blocked))
		attempts = append(attempts, BackendAttempt{Backend: backend, Error: blocked.Error()})
		logging.Log(logging.WARNING_LOG_LEVEL, spec.Kind+" backend unavailable", logParams(backend, map[string]any{"err": blocked.Error()}))
	}
	primaries := b.AvailableBackends(ctx, b.PrimaryOrder, b.Availability, recordBlocked)
	fallbacks := b.AvailableBackends(ctx, b.FallbackOrder, b.Availability, recordBlocked)
	if len(primaries)+len(fallbacks) == 0 {
		return zero, &RouterError{Kind: spec.Kind, Attempts: attempts, Err: errors.Join(errs...)}
	}
	primary, err := b.ReservePrimary(primaries, fallbacks)
	if err != nil {
		return zero, err
	}
	for index, backend := range AttemptOrder(primary, primaries, fallbacks) {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if err := b.CheckBackend(ctx, backend, b.Availability[backend]); err != nil {
			recordBlocked(backend, err)
			continue
		}
		if index > 0 {
			if err := b.ReserveAttempt(backend); err != nil {
				return zero, err
			}
		}
		usedFallback := index > 0 || (len(b.PrimaryOrder) > 0 && !b.IsPrimary(backend))
		started := time.Now()
		adapter := b.Adapters[backend]
		result, callErr := spec.Call(ctx, adapter)
		if errors.Is(callErr, webaccess.ErrDenied) {
			return zero, callErr
		}
		if callErr == nil {
			callErr = spec.Validate(result)
		}
		attempt := BackendAttempt{Backend: backend, Success: callErr == nil, DurationMs: time.Since(started).Milliseconds()}
		if callErr != nil {
			if weblimit.IsSuspended(callErr) {
				recordBlocked(backend, callErr)
				continue
			}
			empty := errors.Is(callErr, spec.Empty)
			if !empty {
				spec.RecordFailure(backend, adapter, callErr)
			}
			attempt.Error = callErr.Error()
			attempts = append(attempts, attempt)
			errs = append(errs, fmt.Errorf("%s: %w", backend, callErr))
			if !empty && ctx.Err() == nil {
				logging.Log(logging.WARNING_LOG_LEVEL, spec.Kind+" backend failed", logParams(backend, map[string]any{"fallback": usedFallback, "err": callErr.Error()}))
			}
			continue
		}
		attempts = append(attempts, attempt)
		result, reason := spec.Finish(result, backend, usedFallback, attempts)
		b.RecordNext(backend, primary, usedFallback)
		if reason != "" {
			logging.Log(logging.WARNING_LOG_LEVEL, spec.Kind+" backend forced", logParams(backend, map[string]any{"reason": reason, "attempts": len(attempts)}))
		} else {
			logging.Log(logging.INFO_LOG_LEVEL, spec.Kind+" backend completed", logParams(backend, map[string]any{"fallback": usedFallback, "attempts": len(attempts)}))
		}
		return result, nil
	}
	b.RecordNext(primary, primary, true)
	return zero, &RouterError{Kind: spec.Kind, Attempts: attempts, Err: errors.Join(errs...)}
}

func (p *BalancePlanner) AvailableBackends(ctx context.Context, order []string, availability map[string]func(context.Context) error, blocked func(string, error)) []string {
	var selected []string
	for _, backend := range order {
		if err := p.CheckBackend(ctx, backend, availability[backend]); err != nil {
			blocked(backend, err)
			continue
		}
		selected = append(selected, backend)
	}
	return selected
}

func ForcedReason(selected string, attempts []BackendAttempt) string {
	var prior []string
	for _, attempt := range attempts {
		if attempt.Success && attempt.Backend == selected {
			break
		}
		if attempt.Error == "" {
			continue
		}
		prior = append(prior, attempt.Backend+": "+attempt.Error)
	}
	if len(prior) == 0 {
		return ""
	}
	return "using " + selected + " because " + strings.Join(prior, "; ")
}
