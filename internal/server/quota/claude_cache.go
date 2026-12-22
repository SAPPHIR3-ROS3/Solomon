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

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

const (
	claudeUsageURL        = claudeAPIBaseURL + "/api/oauth/usage?" + claudeResetProgram + "=1&skip_spend=1"
	claudeUsageSchema     = 2
	claudeUsageTTL        = 20 * time.Minute
	claudeUsageMaxBackoff = time.Hour
	// Bars older than this are shown together with the time they were read.
	claudeUsageStaleAfter = 30 * time.Minute
)

// claudeUsageState is kept on disk so restarts and other Solomon processes share one request budget.
type claudeUsageState struct {
	Schema    int               `json:"schema"`
	Token     string            `json:"token"`
	Bars      []apiQuotaBar     `json:"bars,omitempty"`
	FetchedAt time.Time         `json:"fetched_at"`
	RetryAt   time.Time         `json:"retry_at"`
	Failures  int               `json:"failures,omitempty"`
	Grant     string            `json:"grant,omitempty"`
	Claim     *claudeResetClaim `json:"claim,omitempty"`
}

type claudeUsageCache struct {
	mu    sync.Mutex
	state claudeUsageState
}

var claudeUsage claudeUsageCache

func claudeUsagePath() string {
	home, err := paths.SolomonHome()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "cache", "claude-usage.json")
}

// load answers from the cache while it is fresh or the endpoint asked to wait, and fetches otherwise.
func (c *claudeUsageCache) load(ctx context.Context, client *http.Client, bearer string, now time.Time) apiProviderQuota {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.restore(bearer)
	return c.loadLocked(ctx, client, bearer, now)
}

func (c *claudeUsageCache) restore(bearer string) {
	if data, err := os.ReadFile(claudeUsagePath()); err == nil {
		var saved claudeUsageState
		if json.Unmarshal(data, &saved) == nil {
			c.state = saved
		}
	}
	sum := sha256.Sum256([]byte(bearer))
	if token := hex.EncodeToString(sum[:8]); c.state.Token != token {
		c.state = claudeUsageState{Token: token}
	}
}

func (c *claudeUsageCache) loadLocked(ctx context.Context, client *http.Client, bearer string, now time.Time) apiProviderQuota {
	if now.Before(c.state.RetryAt) {
		return c.state.limited(now)
	}
	if age := now.Sub(c.state.FetchedAt); c.state.Schema == claudeUsageSchema && len(c.state.Bars) > 0 && age >= 0 && age < claudeUsageTTL {
		return apiProviderQuota{Bars: c.state.Bars}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, claudeUsageURL, nil)
	if err != nil {
		return apiProviderQuota{Error: err.Error()}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", quotaUserAgent("claude"))
	for key, value := range claudeQuotaHeaders(bearer) {
		req.Header.Set(key, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		return apiProviderQuota{Error: err.Error()}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusTooManyRequests {
		c.state.Failures++
		c.state.RetryAt = now.Add(claudeUsageBackoff(resp.Header.Get("Retry-After"), c.state.Failures, now))
		_ = c.save()
		return c.state.limited(now)
	}
	if err != nil {
		return apiProviderQuota{Error: err.Error()}
	}
	if resp.StatusCode != http.StatusOK {
		return apiProviderQuota{Error: quotaErrorFromBody(resp.Status, body)}
	}
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return apiProviderQuota{Error: err.Error()}
	}
	bars := quotaBarsFromPayload(payload, "claude")
	if len(bars) == 0 {
		return apiProviderQuota{Error: "quota fields missing"}
	}
	c.state = claudeUsageState{Schema: claudeUsageSchema, Token: c.state.Token, Bars: bars, FetchedAt: now, Grant: claudeNextGrant(payload), Claim: c.state.Claim}
	_ = c.save()
	return apiProviderQuota{Bars: bars}
}

func (c *claudeUsageCache) save() error {
	path := claudeUsagePath()
	if path == "" {
		return errors.New("Solomon home is not available")
	}
	data, err := json.Marshal(c.state)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func (s claudeUsageState) limited(now time.Time) apiProviderQuota {
	next := s.RetryAt.Local().Format("15:04")
	if len(s.Bars) == 0 {
		return apiProviderQuota{Error: "Claude is limiting usage checks. Next check after " + next + ".", rateLimited: true}
	}
	quota := apiProviderQuota{Bars: s.Bars, rateLimited: true}
	if now.Sub(s.FetchedAt) >= claudeUsageStaleAfter {
		quota.Error = "Usage as of " + s.FetchedAt.Local().Format("2006-01-02 15:04") + ". Claude is limiting usage checks; next check after " + next + "."
	}
	return quota
}

// claudeUsageBackoff honors Retry-After, and never retries sooner than an exponential delay.
func claudeUsageBackoff(retryAfter string, failures int, now time.Time) time.Duration {
	delay := claudeUsageTTL
	for i := 1; i < failures && delay < claudeUsageMaxBackoff; i++ {
		delay *= 2
	}
	delay = min(delay, claudeUsageMaxBackoff)
	retryAfter = strings.TrimSpace(retryAfter)
	if seconds, err := strconv.Atoi(retryAfter); err == nil {
		return max(delay, time.Duration(seconds)*time.Second)
	}
	if at, err := http.ParseTime(retryAfter); err == nil {
		return max(delay, at.Sub(now))
	}
	return delay
}

// ClaudeUsageForTest loads Claude usage through client at the given time.
func ClaudeUsageForTest(ctx context.Context, client *http.Client, bearer string, now time.Time) (bars []QuotaBarForTest, message string) {
	quota := claudeUsage.load(ctx, client, bearer, now)
	for _, bar := range quota.Bars {
		bars = append(bars, QuotaBarForTest{Label: bar.Label, Percent: bar.Percent, Detail: bar.Detail})
	}
	return bars, quota.Error
}

// ResetClaudeUsageForTest drops the in-memory state, as a restart does.
func ResetClaudeUsageForTest() {
	claudeUsage.mu.Lock()
	defer claudeUsage.mu.Unlock()
	claudeUsage.state = claudeUsageState{}
}
