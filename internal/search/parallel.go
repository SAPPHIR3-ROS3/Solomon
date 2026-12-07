package search

import (
	"context"
	"fmt"
	"strings"
)

const (
	ParallelAdapterName    = "parallel"
	ParallelSearchToolName = "web_search"
	ParallelFetchToolName  = "web_fetch"
)

// ParallelAdapter translates Solomon's neutral request into the current
// Parallel Search MCP contract. objective stays natural language. search_queries
// are keyword queries of at most six words, without quotes or boolean operators.
// max-results and other advanced settings are connection-level, so the adapter
// trims the returned list locally.
type ParallelAdapter struct {
	caller     MCPToolCaller
	server     string
	searchTool string
}

func NewParallelAdapter(caller MCPToolCaller, serverName string) (*ParallelAdapter, error) {
	if caller == nil {
		return nil, fmt.Errorf("parallel adapter: MCP caller is required")
	}
	serverName = strings.TrimSpace(serverName)
	if serverName == "" {
		return nil, fmt.Errorf("parallel adapter: server name is required")
	}
	return &ParallelAdapter{caller: caller, server: serverName, searchTool: ParallelSearchToolName}, nil
}

func (a *ParallelAdapter) Search(ctx context.Context, req Request) (Response, error) {
	if a == nil || a.caller == nil {
		return Response{}, fmt.Errorf("parallel: MCP caller unavailable")
	}
	query := strings.TrimSpace(req.Query)
	if query == "" {
		return Response{}, fmt.Errorf("parallel: empty query")
	}
	max := req.MaxResults
	if max <= 0 {
		max = defaultSearchResults
	}

	intent := strings.TrimSpace(req.Intent)
	if intent == "" {
		intent = "web search: " + query
	}
	args := map[string]any{
		"objective":      query,
		"search_queries": parallelSearchQueries(query, req.Extras),
	}
	if sessionID := extraString(req.Extras, "sessionID", "session_id"); sessionID != "" {
		args["session_id"] = sessionID
	}
	if modelName := extraString(req.Extras, "modelName", "model_name"); modelName != "" {
		args["model_name"] = modelName
	}
	if objective := extraString(req.Extras, "objective"); objective != "" {
		args["objective"] = objective
	}

	raw, err := a.caller.CallInternalTool(ctx, a.server, a.searchTool, intent, args)
	if err != nil {
		return Response{}, fmt.Errorf("parallel: %w", err)
	}
	response, err := normalizeMCPResponse(raw, ParallelAdapterName, max)
	if err != nil {
		return Response{}, err
	}
	return response, nil
}

func parallelSearchQueries(query string, extras map[string]any) []string {
	if queries := extraStringSlice(extras, "searchQueries", "search_queries"); len(queries) > 0 {
		if len(queries) > 5 {
			queries = queries[:5]
		}
		return queries
	}
	return []string{parallelKeywordQuery(query)}
}

// parallelKeywordQuery keeps the full natural-language request in objective
// while supplying the MCP tool with a compact query in its recommended shape.
func parallelKeywordQuery(query string) string {
	selected := make([]string, 0, 6)
	for _, word := range strings.Fields(strings.TrimSpace(query)) {
		clean := strings.Trim(word, ".,;:!?()[]{}\"'“”")
		if clean == "" || strings.Contains(clean, "://") || parallelStopWords[strings.ToLower(clean)] {
			continue
		}
		selected = append(selected, clean)
		if len(selected) == 6 {
			break
		}
	}
	if len(selected) == 0 {
		return strings.TrimSpace(query)
	}
	return strings.Join(selected, " ")
}

var parallelStopWords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "about": true, "or": true,
	"for": true, "from": true, "how": true, "in": true, "is": true,
	"of": true, "on": true, "the": true, "to": true,
	"what": true, "when": true, "where": true, "which": true,
	"who": true, "with": true,
}

func extraString(extras map[string]any, keys ...string) string {
	for _, key := range keys {
		value, ok := extras[key]
		if !ok {
			continue
		}
		if text, ok := value.(string); ok {
			return strings.TrimSpace(text)
		}
	}
	return ""
}

func extraStringSlice(extras map[string]any, keys ...string) []string {
	for _, key := range keys {
		value, ok := extras[key]
		if !ok || value == nil {
			continue
		}
		var out []string
		switch items := value.(type) {
		case []string:
			out = append(out, items...)
		case []any:
			for _, item := range items {
				if text, ok := item.(string); ok {
					out = append(out, text)
				}
			}
		}
		filtered := out[:0]
		for _, item := range out {
			if item = strings.TrimSpace(item); item != "" {
				filtered = append(filtered, item)
			}
		}
		if len(filtered) > 0 {
			return filtered
		}
	}
	return nil
}
