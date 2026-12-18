package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

func signatureFind(pattern string, files bool, intent string) {}

var findDump = toolDump{"find", "files=true: glob listing sorted by mtime desc. files=false: regexp content search. Both modes support optional timeoutSeconds (default 60s), pathGlob, outputMode, context lines, headLimit.", signatureFind}

type findArgs struct {
	Pattern         string `json:"pattern"`
	Files           bool   `json:"files"`
	Path            string `json:"path"`
	PathGlob        string `json:"pathGlob"`
	OutputMode      string `json:"outputMode"`
	CaseInsensitive bool   `json:"caseInsensitive"`
	ContextBefore   *int   `json:"contextBefore"`
	ContextAfter    *int   `json:"contextAfter"`
	Context         *int   `json:"context"`
	HeadLimit       *int   `json:"headLimit"`
	Multiline       bool   `json:"multiline"`
	TimeoutSeconds  *int   `json:"timeoutSeconds,omitempty"`
}

func execFind(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		return nil, err
	}
	var a findArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	if sec := parseOptionalTimeoutSecs(rawMap); sec != nil && *sec > 0 {
		a.TimeoutSeconds = sec
	} else {
		a.TimeoutSeconds = nil
	}
	if a.Pattern == "" {
		return nil, fmt.Errorf("pattern required")
	}
	root, err := jailedPath(env, a.Path)
	if err != nil {
		return nil, err
	}
	if a.Files {
		return execFindPaths(ctx, env, root, &a)
	}
	return execFindText(ctx, env, root, &a)
}

const findDefaultTimeout = time.Minute

func findTimeoutDuration(a *findArgs) time.Duration {
	if a == nil || a.TimeoutSeconds == nil || *a.TimeoutSeconds <= 0 {
		return findDefaultTimeout
	}
	return time.Duration(*a.TimeoutSeconds) * time.Second
}

func findRunContext(ctx context.Context, a *findArgs) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, findTimeoutDuration(a))
}
