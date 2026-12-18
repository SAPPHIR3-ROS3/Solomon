package webfetch

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
)

type MCPAdapterServer = search.MCPAdapterServer

type RouterOptions struct {
	Store    search.BalanceStore
	Now      func() time.Time
	Fallback Fetcher
}

type Router struct {
	search.Backends[Fetcher]
}

func NewRouter(adapters map[string]Fetcher, options RouterOptions) *Router {
	return &Router{search.NewBackends("web fetch", adapters, options.Fallback, options.Store, options.Now)}
}

func NewMCPRouter(caller MCPToolCaller, servers []MCPAdapterServer, options RouterOptions) (*Router, error) {
	adapters, availability, err := search.BuildMCPBackends("web fetch", caller, servers, func(adapter, server string) (Fetcher, bool, error) {
		switch adapter {
		case ExaAdapterName:
			fetcher, err := NewExaFetcher(caller, server)
			return fetcher, true, err
		case ParallelAdapterName:
			fetcher, err := NewParallelFetcher(caller, server)
			return fetcher, true, err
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

func (r *Router) Fetch(ctx context.Context, req Request) (Result, error) {
	if r == nil {
		return Result{}, errors.New("web fetch router unavailable")
	}
	return search.Route(ctx, &r.Backends, search.RouteSpec[Fetcher, Result]{
		Kind:     "web fetch",
		LogKey:   "url",
		LogValue: req.URL,
		Empty:    ErrNoContent,
		Call:     func(ctx context.Context, f Fetcher) (Result, error) { return f.Fetch(ctx, req) },
		Validate: func(result Result) error {
			if strings.TrimSpace(result.Markdown) == "" {
				return ErrNoContent
			}
			return nil
		},
		RecordFailure: func(backend string, f Fetcher, err error) {
			var invalidURL invalidFetchURL
			if _, native := f.(*NativeCloakFetcher); !native && !errors.As(err, &invalidURL) {
				r.RecordFailure(ctx, backend, err, r.Availability[backend] != nil)
			}
		},
		Finish: func(result Result, backend string, fallback bool, attempts []Attempt) (Result, string) {
			result = withFetchMetadata(result, backend, fallback, attempts)
			return result, result.Metadata.Reason
		},
	})
}
