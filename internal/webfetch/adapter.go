package webfetch

import (
	"context"
	"errors"
	"strings"
	"time"
)

var ErrNoContent = errors.New("fetch returned no content")

// Request is the provider-neutral fetch request used by native web adapters.
// Intent is kept separate from Extras so every MCP call can use Solomon's
// standard intent-aware logging path.
type Request struct {
	URL            string
	TimeoutSeconds int
	Intent         string
	Extras         map[string]any
}

// Fetcher is the runtime-owned web content fetch surface. FetchURL remains
// available as the legacy direct HTTP implementation during migration.
type Fetcher interface {
	Fetch(context.Context, Request) (Result, error)
}

type Attempt struct {
	Backend    string `json:"backend"`
	Success    bool   `json:"success"`
	Error      string `json:"error,omitempty"`
	DurationMs int64  `json:"durationMs,omitempty"`
}

type Metadata struct {
	Provider     string         `json:"provider,omitempty"`
	Adapter      string         `json:"adapter,omitempty"`
	Fallback     bool           `json:"fallback,omitempty"`
	Reason       string         `json:"reason,omitempty"`
	Partial      bool           `json:"partial,omitempty"`
	Attempts     []Attempt      `json:"attempts,omitempty"`
	ProviderData map[string]any `json:"providerData,omitempty"`
}

func ForcedReason(selected string, attempts []Attempt) string {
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

func withFetchMetadata(result Result, provider string, fallback bool, attempts []Attempt) Result {
	metadata := result.Metadata
	if metadata == nil {
		metadata = &Metadata{}
	}
	if metadata.Provider == "" {
		metadata.Provider = provider
	}
	if metadata.Adapter == "" {
		metadata.Adapter = provider
	}
	metadata.Fallback = fallback
	reason := ForcedReason(provider, attempts)
	if reason != "" {
		metadata.Fallback = true
		metadata.Reason = reason
	}
	metadata.Attempts = append(metadata.Attempts, attempts...)
	result.Metadata = metadata
	return result
}

func fetchTimeout(request Request) time.Duration {
	seconds := request.TimeoutSeconds
	if seconds <= 0 {
		seconds = DefaultTimeoutS
	}
	if seconds > MaxTimeoutSecs {
		seconds = MaxTimeoutSecs
	}
	return time.Duration(seconds) * time.Second
}
