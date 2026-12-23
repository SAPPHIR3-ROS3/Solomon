package quota

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	claudeint "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/claude"
)

const (
	claudeUsageSchema     = 5
	claudeUsageTTL        = 20 * time.Minute
	claudeUsageRetry      = 5 * time.Minute
	claudeUsageMaxBackoff = time.Hour
	// Bars older than this are shown together with the time they were read.
	claudeUsageStaleAfter = 30 * time.Minute
	// Usage and banked resets share an endpoint that rejects requests sent close together.
	claudeRequestGap = 5 * time.Minute
)

type claudePlanReader func(context.Context) (claudeint.PlanUsage, error)

// claudeUsageState is kept on disk so restarts and other Solomon processes share one request budget.
type claudeUsageState struct {
	Schema      int           `json:"schema"`
	Bars        []apiQuotaBar `json:"bars,omitempty"`
	FetchedAt   time.Time     `json:"fetched_at"`
	RequestedAt time.Time     `json:"requested_at"`
	RetryAt     time.Time     `json:"retry_at"`
	Failures    int           `json:"failures,omitempty"`
}

type claudeUsageCache struct {
	mu    sync.Mutex
	state claudeUsageState
	saved bool
}

var claudeUsage claudeUsageCache

func (c *claudeUsageCache) load(ctx context.Context, read claudePlanReader, now time.Time) apiProviderQuota {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.restore()
	if now.Before(c.state.RetryAt) {
		return c.state.waiting(now)
	}
	if age := now.Sub(c.state.FetchedAt); len(c.state.Bars) > 0 && age >= 0 && age < claudeUsageTTL {
		return apiProviderQuota{Bars: c.state.Bars}
	}
	c.state.RequestedAt = now
	usage, err := read(ctx)
	if err != nil {
		return apiProviderQuota{Error: "Claude quota unavailable: " + err.Error()}
	}
	if !usage.Available {
		return apiProviderQuota{Error: "Claude quota unavailable: the Claude CLI login reports no subscription limits"}
	}
	bars := quotaBarsFromPayload(usage.RateLimits, "claude")
	if len(bars) == 0 {
		c.state.Failures++
		c.state.RetryAt = now.Add(claudeBackoff(claudeUsageRetry, c.state.Failures))
		c.save()
		return c.state.waiting(now)
	}
	c.state = claudeUsageState{Bars: bars, FetchedAt: now, RequestedAt: now}
	c.save()
	return apiProviderQuota{Bars: bars}
}

// nextRequest is the earliest time another request may follow the last usage check.
func (c *claudeUsageCache) nextRequest() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	last := c.state.RequestedAt
	if c.state.FetchedAt.After(last) {
		last = c.state.FetchedAt
	}
	if last.IsZero() {
		return time.Time{}
	}
	return last.Add(claudeRequestGap)
}

func (c *claudeUsageCache) restore() {
	data, err := os.ReadFile(claudeint.UsageCachePath())
	if errors.Is(err, fs.ErrNotExist) && c.saved {
		c.state, c.saved = claudeUsageState{}, false
	}
	if err != nil {
		return
	}
	var saved claudeUsageState
	if json.Unmarshal(data, &saved) == nil && saved.Schema == claudeUsageSchema {
		c.state, c.saved = saved, true
	}
}

func (c *claudeUsageCache) save() {
	c.state.Schema = claudeUsageSchema
	c.saved = saveClaudeState(claudeint.UsageCachePath(), c.state) == nil
}

func (c *claudeUsageCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = os.Remove(claudeint.UsageCachePath())
	c.state, c.saved = claudeUsageState{}, false
}

func (s claudeUsageState) waiting(now time.Time) apiProviderQuota {
	next := s.RetryAt.Local().Format("15:04")
	if len(s.Bars) == 0 {
		return apiProviderQuota{Error: "Claude did not return its usage. Next check after " + next + ".", noRelogin: true}
	}
	quota := apiProviderQuota{Bars: s.Bars, noRelogin: true}
	if now.Sub(s.FetchedAt) >= claudeUsageStaleAfter {
		quota.Error = "Usage as of " + s.FetchedAt.Local().Format("2006-01-02 15:04") + ". Claude did not return newer values; next check after " + next + "."
	}
	return quota
}

func claudeBackoff(delay time.Duration, failures int) time.Duration {
	for i := 1; i < failures && delay < claudeUsageMaxBackoff; i++ {
		delay *= 2
	}
	return min(delay, claudeUsageMaxBackoff)
}

func saveClaudeState(path string, state any) error {
	if path == "" {
		return errors.New("Solomon home is not available")
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func ClaudeUsageForTest(ctx context.Context, read func(context.Context) (claudeint.PlanUsage, error), now time.Time) (bars []QuotaBarForTest, message string) {
	quota := claudeUsage.load(ctx, read, now)
	return quotaBarsForTest(quota.Bars), quota.Error
}

// ResetClaudeUsageForTest drops the in-memory state, as a restart does.
func ResetClaudeUsageForTest() {
	claudeUsage.mu.Lock()
	claudeUsage.state, claudeUsage.saved = claudeUsageState{}, false
	claudeUsage.mu.Unlock()
	claudeResets.mu.Lock()
	claudeResets.state = claudeResetState{}
	claudeResets.mu.Unlock()
}
