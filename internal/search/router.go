package search

import (
	"context"
	"errors"
	"time"
)

type RouterOptions struct {
	Store    BalanceStore
	Now      func() time.Time
	Fallback Engine
}

type Router struct {
	Backends[Engine]
}

func NewRouter(adapters map[string]Engine, options RouterOptions) *Router {
	return &Router{NewBackends("web search", adapters, options.Fallback, options.Store, options.Now)}
}

func NewMCPRouter(caller MCPToolCaller, servers []MCPAdapterServer, options RouterOptions) (*Router, error) {
	adapters, availability, err := BuildMCPBackends("web search", caller, servers, func(adapter, server string) (Engine, bool, error) {
		switch adapter {
		case ExaAdapterName:
			engine, err := NewExaAdapter(caller, server)
			return engine, true, err
		case ParallelAdapterName:
			engine, err := NewParallelAdapter(caller, server)
			return engine, true, err
		}
		return nil, false, nil
	})
	if err != nil {
		return nil, err
	}
	router := NewRouter(adapters, options)
	router.Availability = availability
	return router, nil
}

func (r *Router) Search(ctx context.Context, req Request) (Response, error) {
	if r == nil {
		return Response{}, errors.New("web search router unavailable")
	}
	return Route(ctx, &r.Backends, RouteSpec[Engine, Response]{
		Kind:     "web search",
		LogKey:   "query",
		LogValue: req.Query,
		Empty:    ErrNoResults,
		Call:     func(ctx context.Context, e Engine) (Response, error) { return e.Search(ctx, req) },
		Validate: func(response Response) error {
			if len(response.Hits) == 0 {
				return ErrNoResults
			}
			return nil
		},
		RecordFailure: func(backend string, e Engine, err error) {
			_, native := e.(*NativeCloakAdapter)
			r.RecordFailure(ctx, backend, err, native || r.Availability[backend] != nil)
		},
		Finish: func(response Response, backend string, fallback bool, attempts []BackendAttempt) (Response, string) {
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
			metadata.Fallback = fallback || reason != ""
			metadata.Reason = reason
			metadata.Attempts = append(metadata.Attempts, attempts...)
			response.Metadata = metadata
			return response, reason
		},
	})
}
