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

// MCPAdapterServer identifies one internal MCP server without exposing its
// transport, headers, environment, or other configuration secrets.
type MCPAdapterServer struct {
	ServerName string
	Adapter    string
}

type RouterOptions struct {
	Store    BalanceStore
	Now      func() time.Time
	Fallback Engine
}

// Router balances requests among configured web-search adapters. A backend
// attempt is reserved before the call, so failures are counted just like
// successful requests and the monthly usage stays balanced across fallbacks.
type Router struct {
	BalancePlanner
	adapters     map[string]Engine
	availability map[string]func(context.Context) error
}

// RouterError reports that every selected backend failed. Its Unwrap method
// preserves errors.Is checks such as errors.Is(err, ErrNoResults).
type RouterError struct {
	Attempts []BackendAttempt
	Err      error
}

func (e *RouterError) Error() string {
	if e == nil || e.Err == nil {
		return "web search backends failed"
	}
	return "web search backends failed: " + e.Err.Error()
}

func (e *RouterError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func NewRouter(adapters map[string]Engine, options RouterOptions) *Router {
	normalized := make(map[string]Engine, len(adapters))
	for name, adapter := range adapters {
		name = strings.TrimSpace(strings.ToLower(name))
		if name == "" || adapter == nil {
			continue
		}
		normalized[name] = adapter
	}
	if options.Fallback != nil {
		normalized[CloakAdapterName] = options.Fallback
	}
	names := make([]string, 0, len(normalized))
	for name := range normalized {
		names = append(names, name)
	}
	return &Router{
		BalancePlanner: NewBalancePlanner("web search", names, options.Store, options.Now),
		adapters:       normalized,
	}
}

// NewMCPRouter creates only the adapters Solomon knows how to host. Unknown
// internal adapter labels are ignored and logged so one optional backend does
// not disable another valid backend from the same mcp.json.
func NewMCPRouter(caller MCPToolCaller, servers []MCPAdapterServer, options RouterOptions) (*Router, error) {
	availability := make(map[string]func(context.Context) error)
	adapters := make(map[string]Engine)
	seenServers := make(map[string]bool)
	for _, spec := range servers {
		serverName := strings.TrimSpace(spec.ServerName)
		adapterName := strings.TrimSpace(strings.ToLower(spec.Adapter))
		if serverName == "" || adapterName == "" {
			continue
		}
		if seenServers[serverName] {
			logging.Log(logging.WARNING_LOG_LEVEL, "duplicate internal web-search MCP server ignored", logging.LogOptions{Params: map[string]any{"server": serverName, "adapter": adapterName}})
			continue
		}
		seenServers[serverName] = true
		if _, exists := adapters[adapterName]; exists {
			logging.Log(logging.WARNING_LOG_LEVEL, "duplicate internal web-search adapter ignored", logging.LogOptions{Params: map[string]any{"server": serverName, "adapter": adapterName}})
			continue
		}
		var (
			engine Engine
			err    error
		)
		switch adapterName {
		case ExaAdapterName:
			engine, err = NewExaAdapter(caller, serverName)
		case ParallelAdapterName:
			engine, err = NewParallelAdapter(caller, serverName)
		case CloakAdapterName:
			logging.Log(logging.INFO_LOG_LEVEL, "legacy Cloak MCP adapter ignored; use the native fallback", logging.LogOptions{Params: map[string]any{"server": serverName}})
			continue
		default:
			logging.Log(logging.WARNING_LOG_LEVEL, "unknown internal web-search adapter", logging.LogOptions{Params: map[string]any{"server": serverName, "adapter": adapterName}})
			continue
		}
		if err != nil {
			return nil, err
		}
		adapters[adapterName] = engine
		if checker, ok := caller.(weblimit.MCPAvailability); ok {
			availability[adapterName] = func(ctx context.Context) error {
				return checker.CheckInternalRateLimit(ctx, serverName)
			}
		}
	}
	router := NewRouter(adapters, options)
	router.availability = availability
	return router, nil
}

func (r *Router) Search(ctx context.Context, req Request) (Response, error) {
	if r == nil {
		return Response{}, errors.New("web search router unavailable")
	}
	if len(r.adapters) == 0 {
		return Response{}, errors.New("web search router has no configured adapters")
	}
	errs := make([]error, 0, len(r.adapters))
	attempts := make([]BackendAttempt, 0, len(r.adapters))
	recordBlocked := func(backend string, blocked error) {
		errs = append(errs, fmt.Errorf("%s: %w", backend, blocked))
		attempts = append(attempts, BackendAttempt{Backend: backend, Error: blocked.Error()})
		logging.Log(logging.WARNING_LOG_LEVEL, "web search backend unavailable", logging.LogOptions{Params: map[string]any{
			"backend": backend, "query": req.Query, "err": blocked.Error(),
		}})
	}
	check := func(backend string) error {
		return r.CheckBackend(ctx, backend, r.availability[backend])
	}
	available := func(order []string) []string {
		var selected []string
		for _, backend := range order {
			if err := check(backend); err != nil {
				recordBlocked(backend, err)
				continue
			}
			selected = append(selected, backend)
		}
		return selected
	}
	primaries, fallbacks := available(r.PrimaryOrder), available(r.FallbackOrder)
	if len(primaries)+len(fallbacks) == 0 {
		return Response{}, &RouterError{Attempts: attempts, Err: errors.Join(errs...)}
	}
	primary, err := r.ReservePrimary(primaries, fallbacks)
	if err != nil {
		return Response{}, err
	}
	order := AttemptOrder(primary, primaries, fallbacks)
	for index, backend := range order {
		if err := ctx.Err(); err != nil {
			return Response{}, err
		}
		if err := check(backend); err != nil {
			recordBlocked(backend, err)
			continue
		}
		if index > 0 {
			if err := r.ReserveAttempt(backend); err != nil {
				return Response{}, err
			}
		}
		usedFallback := index > 0 || (len(r.PrimaryOrder) > 0 && !r.IsPrimary(backend))
		started := time.Now()
		response, callErr := r.adapters[backend].Search(ctx, req)
		if errors.Is(callErr, webaccess.ErrDenied) {
			return Response{}, callErr
		}
		if callErr == nil && len(response.Hits) == 0 {
			callErr = ErrNoResults
		}
		attempt := BackendAttempt{Backend: backend, Success: callErr == nil, DurationMs: time.Since(started).Milliseconds()}
		if callErr != nil {
			if weblimit.IsSuspended(callErr) {
				recordBlocked(backend, callErr)
				continue
			}
			if !errors.Is(callErr, ErrNoResults) {
				_, native := r.adapters[backend].(*NativeCloakAdapter)
				r.RecordFailure(ctx, backend, callErr, native || r.availability[backend] != nil)
			}
			attempt.Error = callErr.Error()
			attempts = append(attempts, attempt)
			errs = append(errs, fmt.Errorf("%s: %w", backend, callErr))
			if !errors.Is(callErr, ErrNoResults) && ctx.Err() == nil {
				logging.Log(logging.WARNING_LOG_LEVEL, "web search backend failed", logging.LogOptions{Params: map[string]any{
					"backend": backend, "query": req.Query, "fallback": usedFallback, "err": callErr.Error(),
				}})
			}
			continue
		}
		attempts = append(attempts, attempt)
		response.Engine = backend
		metadata := response.Metadata
		if metadata == nil {
			metadata = &ResponseMetadata{}
		}
		if metadata.Provider == "" {
			metadata.Provider = backend
		}
		if metadata.Adapter == "" {
			metadata.Adapter = backend
		}
		reason := ForcedReason(backend, attempts)
		metadata.Fallback = usedFallback || reason != ""
		metadata.Reason = reason
		metadata.Attempts = append(metadata.Attempts, attempts...)
		response.Metadata = metadata
		r.RecordNext(backend, primary, usedFallback)
		if reason != "" {
			logging.Log(logging.WARNING_LOG_LEVEL, "web search backend forced", logging.LogOptions{Params: map[string]any{
				"backend": backend, "query": req.Query, "reason": reason, "attempts": len(attempts),
			}})
		} else {
			logging.Log(logging.INFO_LOG_LEVEL, "web search backend completed", logging.LogOptions{Params: map[string]any{
				"backend": backend, "query": req.Query, "fallback": usedFallback, "attempts": len(attempts),
			}})
		}
		return response, nil
	}
	r.RecordNext(primary, primary, true)
	return Response{}, &RouterError{Attempts: attempts, Err: errors.Join(errs...)}
}
