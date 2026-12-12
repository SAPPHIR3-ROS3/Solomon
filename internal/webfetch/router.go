package webfetch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/weblimit"
)

type MCPAdapterServer struct {
	ServerName string
	Adapter    string
}

type RouterOptions struct {
	Store    search.BalanceStore
	Now      func() time.Time
	Fallback Fetcher
}

type Router struct {
	search.BalancePlanner
	adapters     map[string]Fetcher
	availability map[string]func(context.Context) error
}

type RouterError struct {
	Attempts []Attempt
	Err      error
}

func (e *RouterError) Error() string {
	if e == nil || e.Err == nil {
		return "web fetch backends failed"
	}
	return "web fetch backends failed: " + e.Err.Error()
}

func (e *RouterError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func NewRouter(adapters map[string]Fetcher, options RouterOptions) *Router {
	normalized := make(map[string]Fetcher, len(adapters))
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
		BalancePlanner: search.NewBalancePlanner("web fetch", names, options.Store, options.Now),
		adapters:       normalized,
	}
}

func NewMCPRouter(caller MCPToolCaller, servers []MCPAdapterServer, options RouterOptions) (*Router, error) {
	availability := make(map[string]func(context.Context) error)
	adapters := make(map[string]Fetcher)
	seenServers := map[string]bool{}
	for _, spec := range servers {
		serverName := strings.TrimSpace(spec.ServerName)
		adapterName := strings.TrimSpace(strings.ToLower(spec.Adapter))
		if serverName == "" || adapterName == "" {
			continue
		}
		if seenServers[serverName] {
			logging.Log(logging.WARNING_LOG_LEVEL, "duplicate internal web-fetch MCP server ignored", logging.LogOptions{Params: map[string]any{"server": serverName, "adapter": adapterName}})
			continue
		}
		seenServers[serverName] = true
		if _, exists := adapters[adapterName]; exists {
			logging.Log(logging.WARNING_LOG_LEVEL, "duplicate internal web-fetch adapter ignored", logging.LogOptions{Params: map[string]any{"server": serverName, "adapter": adapterName}})
			continue
		}
		var (
			fetcher Fetcher
			err     error
		)
		switch adapterName {
		case ExaAdapterName:
			fetcher, err = NewExaFetcher(caller, serverName)
		case ParallelAdapterName:
			fetcher, err = NewParallelFetcher(caller, serverName)
		case CloakAdapterName:
			logging.Log(logging.INFO_LOG_LEVEL, "legacy Cloak MCP fetcher ignored; use the native fallback", logging.LogOptions{Params: map[string]any{"server": serverName}})
			continue
		default:
			logging.Log(logging.WARNING_LOG_LEVEL, "unknown internal web-fetch adapter", logging.LogOptions{Params: map[string]any{"server": serverName, "adapter": adapterName}})
			continue
		}
		if err != nil {
			return nil, err
		}
		adapters[adapterName] = fetcher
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

func (r *Router) Fetch(ctx context.Context, req Request) (Result, error) {
	if r == nil {
		return Result{}, errors.New("web fetch router unavailable")
	}
	if len(r.adapters) == 0 {
		return Result{}, errors.New("web fetch router has no configured adapters")
	}
	errs := make([]error, 0, len(r.adapters))
	attempts := make([]Attempt, 0, len(r.adapters))
	recordBlocked := func(backend string, blocked error) {
		errs = append(errs, fmt.Errorf("%s: %w", backend, blocked))
		attempts = append(attempts, Attempt{Backend: backend, Error: blocked.Error()})
		logging.Log(logging.WARNING_LOG_LEVEL, "web fetch backend unavailable", logging.LogOptions{Params: map[string]any{
			"backend": backend, "url": req.URL, "err": blocked.Error(),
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
		return Result{}, &RouterError{Attempts: attempts, Err: errors.Join(errs...)}
	}
	primary, err := r.ReservePrimary(primaries, fallbacks)
	if err != nil {
		return Result{}, err
	}
	order := search.AttemptOrder(primary, primaries, fallbacks)
	for index, backend := range order {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		if err := check(backend); err != nil {
			recordBlocked(backend, err)
			continue
		}
		if index > 0 {
			if err := r.ReserveAttempt(backend); err != nil {
				return Result{}, err
			}
		}
		usedFallback := index > 0 || (len(r.PrimaryOrder) > 0 && !r.IsPrimary(backend))
		started := time.Now()
		result, fetchErr := r.adapters[backend].Fetch(ctx, req)
		if errors.Is(fetchErr, webaccess.ErrDenied) {
			return Result{}, fetchErr
		}
		attempt := Attempt{Backend: backend, Success: fetchErr == nil, DurationMs: time.Since(started).Milliseconds()}
		if fetchErr != nil {
			if weblimit.IsSuspended(fetchErr) {
				recordBlocked(backend, fetchErr)
				continue
			}
			var invalidURL invalidFetchURL
			if _, native := r.adapters[backend].(*NativeCloakFetcher); !native && !errors.Is(fetchErr, ErrNoContent) && !errors.As(fetchErr, &invalidURL) {
				r.RecordFailure(ctx, backend, fetchErr, r.availability[backend] != nil)
			}
			attempt.Error = fetchErr.Error()
			attempts = append(attempts, attempt)
			errs = append(errs, fmt.Errorf("%s: %w", backend, fetchErr))
			logging.Log(logging.WARNING_LOG_LEVEL, "web fetch backend failed", logging.LogOptions{Params: map[string]any{
				"backend": backend, "url": req.URL, "fallback": usedFallback, "err": fetchErr.Error(),
			}})
			continue
		}
		if strings.TrimSpace(result.Markdown) == "" {
			fetchErr = fmt.Errorf("%w: %s", ErrNoContent, backend)
			attempt.Success = false
			attempt.Error = fetchErr.Error()
			attempts = append(attempts, attempt)
			errs = append(errs, fetchErr)
			continue
		}
		attempts = append(attempts, attempt)
		result = withFetchMetadata(result, backend, usedFallback, attempts)
		r.RecordNext(backend, primary, usedFallback)
		if result.Metadata != nil && result.Metadata.Reason != "" {
			logging.Log(logging.WARNING_LOG_LEVEL, "web fetch backend forced", logging.LogOptions{Params: map[string]any{
				"backend": backend, "url": req.URL, "reason": result.Metadata.Reason, "attempts": len(attempts),
			}})
		} else {
			logging.Log(logging.INFO_LOG_LEVEL, "web fetch backend completed", logging.LogOptions{Params: map[string]any{
				"backend": backend, "url": req.URL, "fallback": usedFallback, "attempts": len(attempts),
			}})
		}
		return result, nil
	}
	r.RecordNext(primary, primary, true)
	return Result{}, &RouterError{Attempts: attempts, Err: errors.Join(errs...)}
}
