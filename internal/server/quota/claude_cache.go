package quota

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	claudeint "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/claude"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

const claudeResetsURL = claudeAPIBaseURL + "/api/oauth/usage?" + claudeResetProgram + "=1&skip_spend=1"

type claudeResetState struct {
	Token     string            `json:"token"`
	Bars      []apiQuotaBar     `json:"bars,omitempty"`
	FetchedAt time.Time         `json:"fetched_at"`
	RetryAt   time.Time         `json:"retry_at"`
	Failures  int               `json:"failures,omitempty"`
	Grant     string            `json:"grant,omitempty"`
	Claim     *claudeResetClaim `json:"claim,omitempty"`
}

type claudeResetCache struct {
	mu    sync.Mutex
	state claudeResetState
}

var claudeResets claudeResetCache

// claudeResetsPending says when resets that were never read will be checked; it is a wait, not a failure.
type claudeResetsPending time.Time

func (p claudeResetsPending) Error() string {
	return "first check after " + time.Time(p).Local().Format("15:04")
}

func claudeResetsPath() string {
	home, err := paths.SolomonHome()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "cache", "claude-resets.json")
}

func withClaudeResets(ctx context.Context, quota apiProviderQuota) apiProviderQuota {
	if len(quota.Bars) == 0 {
		return quota
	}
	bearer, err := claudeint.AccessToken(ctx)
	if err == nil {
		var bars []apiQuotaBar
		bars, err = claudeResets.load(ctx, providerQuotaHTTPClient, bearer, claudeUsage.nextRequest(), time.Now())
		quota.Bars = replaceOrAppendQuotaBars(quota.Bars, bars)
	}
	var pending claudeResetsPending
	if errors.As(err, &pending) {
		quota.Bars = replaceOrAppendQuotaBars(quota.Bars, []apiQuotaBar{{Label: "Banked resets check", Detail: pending.Error(), HidePercent: true}})
	} else if err != nil && quota.Error == "" {
		quota.Error, quota.noRelogin = "Banked resets unavailable: "+err.Error(), true
	}
	return quota
}

// load answers from the cache while it is fresh, before notBefore or while the endpoint asked to wait, and fetches otherwise.
func (c *claudeResetCache) load(ctx context.Context, client *http.Client, bearer string, notBefore, now time.Time) ([]apiQuotaBar, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.restore(bearer)
	if now.Before(notBefore) && !now.Before(c.state.RetryAt) {
		if c.state.FetchedAt.IsZero() {
			return nil, claudeResetsPending(notBefore)
		}
		return c.state.Bars, nil
	}
	return c.loadLocked(ctx, client, bearer, now)
}

func (c *claudeResetCache) restore(bearer string) {
	if data, err := os.ReadFile(claudeResetsPath()); err == nil {
		var saved claudeResetState
		if json.Unmarshal(data, &saved) == nil {
			c.state = saved
		}
	}
	sum := sha256.Sum256([]byte(bearer))
	if token := hex.EncodeToString(sum[:8]); c.state.Token != token {
		c.state = claudeResetState{Token: token}
	}
}

func (c *claudeResetCache) loadLocked(ctx context.Context, client *http.Client, bearer string, now time.Time) ([]apiQuotaBar, error) {
	if now.Before(c.state.RetryAt) {
		return c.limited()
	}
	if age := now.Sub(c.state.FetchedAt); age >= 0 && age < claudeUsageTTL {
		return c.state.Bars, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, claudeResetsURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", quotaUserAgent("claude"))
	for key, value := range claudeQuotaHeaders(bearer) {
		req.Header.Set(key, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusTooManyRequests {
		c.state.Failures++
		c.state.RetryAt = now.Add(claudeResetBackoff(resp.Header.Get("Retry-After"), c.state.Failures, now))
		_ = c.save()
		return c.limited()
	}
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(quotaErrorFromBody(resp.Status, body))
	}
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	c.state = claudeResetState{Token: c.state.Token, Bars: quotaBarsFromClaudeResets(payload), FetchedAt: now, Grant: claudeNextGrant(payload), Claim: c.state.Claim}
	_ = c.save()
	return c.state.Bars, nil
}

func (c *claudeResetCache) save() error {
	return saveClaudeState(claudeResetsPath(), c.state)
}

func (c *claudeResetCache) limited() ([]apiQuotaBar, error) {
	if !c.state.FetchedAt.IsZero() {
		return c.state.Bars, nil
	}
	return nil, claudeResetsPending(c.state.RetryAt)
}

// claudeResetBackoff honors Retry-After, and never retries sooner than an exponential delay.
func claudeResetBackoff(retryAfter string, failures int, now time.Time) time.Duration {
	delay := claudeBackoff(claudeUsageTTL, failures)
	retryAfter = strings.TrimSpace(retryAfter)
	if seconds, err := strconv.Atoi(retryAfter); err == nil {
		return max(delay, time.Duration(seconds)*time.Second)
	}
	if at, err := http.ParseTime(retryAfter); err == nil {
		return max(delay, at.Sub(now))
	}
	return delay
}

func ClaudeResetsForTest(ctx context.Context, client *http.Client, bearer string, now time.Time) ([]QuotaBarForTest, error) {
	bars, err := claudeResets.load(ctx, client, bearer, claudeUsage.nextRequest(), now)
	return quotaBarsForTest(bars), err
}
