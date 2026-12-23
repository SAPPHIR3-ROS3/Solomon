package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

type PlanUsage struct {
	SubscriptionType string         `json:"subscription_type"`
	Available        bool           `json:"rate_limits_available"`
	RateLimits       map[string]any `json:"rate_limits"`
}

func ReadPlanUsage(ctx context.Context) (PlanUsage, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	base, token, err := ensureAny(ctx)
	if err != nil {
		return PlanUsage{}, err
	}
	return requestPlanUsage(ctx, base, token)
}

func requestPlanUsage(ctx context.Context, base, token string) (PlanUsage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/usage", nil)
	if err != nil {
		return PlanUsage{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := networkhttp.DefaultClient.Do(req)
	if err != nil {
		return PlanUsage{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return PlanUsage{}, err
	}
	var body struct {
		PlanUsage
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return PlanUsage{}, fmt.Errorf("Claude sidecar usage: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return PlanUsage{}, fmt.Errorf("Claude sidecar usage: %s", strings.TrimSpace(body.Error.Message))
	}
	return body.PlanUsage, nil
}

func RequestPlanUsageForTest(ctx context.Context, base, token string) (PlanUsage, error) {
	return requestPlanUsage(ctx, base, token)
}

// UsageCachePath is removed on login, so another account never sees the previous usage.
func UsageCachePath() string {
	home, err := paths.SolomonHome()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "cache", "claude-usage.json")
}
