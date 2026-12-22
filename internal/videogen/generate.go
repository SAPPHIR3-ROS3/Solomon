// Package videogen generates videos with asynchronous video APIs.
package videogen

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/openai/openai-go/v2"
)

const (
	waitLimit        = 30 * time.Minute
	maxVideoBytes    = 512 << 20
	maxPollFailures  = 5
	downloadAttempts = 3
)

// PollInterval is the pause between two checks of a running job.
var PollInterval = 10 * time.Second

// Request describes one video generation.
type Request struct {
	Model      string
	Prompt     string
	FirstFrame *imagegen.Reference
	LastFrame  *imagegen.Reference
	References []imagegen.Reference
	Aspect     imagegen.Aspect
	Resolution string
	Seconds    int
	Audio      *bool
}

// Video is one generated video; Cost is in US dollars when the provider reports it.
type Video struct {
	Data  []byte
	MIME  string
	Model string
	JobID string
	Cost  float64
}

// Generator submits video jobs to one provider and collects their results.
type Generator struct {
	client     openai.Client
	baseURL    string
	openRouter bool
}

// NewGenerator selects the video API matching the provider.
func NewGenerator(p *config.Provider, client openai.Client) (*Generator, error) {
	if p == nil {
		return nil, errors.New("nil provider")
	}
	if p.IsChatGPTSub() || p.IsClaudeSub() || p.IsCursorSub() || p.IsAnthropic() {
		return nil, fmt.Errorf("video generation is not supported for provider %s", p.Name)
	}
	return &Generator{client: client, baseURL: p.BaseURL, openRouter: IsOpenRouter(p.BaseURL)}, nil
}

// IsOpenRouter reports whether the base URL belongs to OpenRouter.
func IsOpenRouter(baseURL string) bool {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	return err == nil && isOpenRouterHost(u.Hostname())
}

func isOpenRouterHost(host string) bool {
	host = strings.ToLower(host)
	return host == "openrouter.ai" || strings.HasSuffix(host, ".openrouter.ai")
}

// Generate submits a job and waits for its video.
func (g *Generator) Generate(ctx context.Context, req Request) (Video, error) {
	submitted, err := g.submit(ctx, req)
	if err != nil {
		return Video{}, err
	}
	if submitted.ID == "" {
		return Video{}, errors.New("the video API returned no job")
	}
	return g.wait(ctx, submitted, req.Model)
}

// Resume waits for the video of a job submitted earlier.
func (g *Generator) Resume(ctx context.Context, jobID, model string) (Video, error) {
	return g.wait(ctx, job{ID: jobID}, model)
}

func (g *Generator) wait(ctx context.Context, current job, model string) (Video, error) {
	waitCtx, cancel := context.WithTimeout(ctx, waitLimit)
	defer cancel()
	unfinished := func(err error) error {
		return fmt.Errorf("video job %s was not collected: %w; it may still finish and be charged, so call again with job %q instead of submitting a new one", current.ID, err, current.ID)
	}
	failures := 0
	for {
		next, err := g.poll(waitCtx, current)
		switch {
		case err != nil:
			failures++
			if waitCtx.Err() != nil || failures >= maxPollFailures || isRejected(err) {
				return Video{}, unfinished(err)
			}
		case next.failed():
			return Video{}, fmt.Errorf("video job %s %s: %s", current.ID, strings.ToLower(next.Status), next.reason())
		case next.completed():
			data, err := g.download(waitCtx, next)
			if err != nil {
				return Video{}, unfinished(err)
			}
			if next.Model != "" {
				model = next.Model
			}
			return Video{Data: data, MIME: videoMIME(data), Model: model, JobID: current.ID, Cost: next.Usage.Cost}, nil
		default:
			failures = 0
			current = next
		}
		select {
		case <-waitCtx.Done():
			return Video{}, unfinished(waitCtx.Err())
		case <-time.After(PollInterval):
		}
	}
}

func isRejected(err error) bool {
	var apiErr *openai.Error
	if !errors.As(err, &apiErr) {
		return false
	}
	code := apiErr.StatusCode
	return code >= 400 && code < 500 && code != http.StatusRequestTimeout && code != http.StatusTooManyRequests
}
