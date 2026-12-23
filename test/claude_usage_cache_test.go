package test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/claude"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/quota"
)

type claudeUsageStub struct {
	calls int
	usage claude.PlanUsage
	err   error
}

func newClaudeUsageStub(t *testing.T) (*claudeUsageStub, func(now time.Time) (int, string)) {
	t.Helper()
	setSolomonHome(t, t.TempDir())
	quota.ResetClaudeUsageForTest()
	t.Cleanup(quota.ResetClaudeUsageForTest)
	stub := &claudeUsageStub{usage: claude.PlanUsage{Available: true, RateLimits: map[string]any{"five_hour": map[string]any{"utilization": 8.0}}}}
	read := func(context.Context) (claude.PlanUsage, error) {
		stub.calls++
		return stub.usage, stub.err
	}
	return stub, func(now time.Time) (int, string) {
		bars, message := quota.ClaudeUsageForTest(t.Context(), read, now)
		return len(bars), message
	}
}

func TestClaudeUsageIsCachedBetweenPolls(t *testing.T) {
	stub, load := newClaudeUsageStub(t)
	start := time.Now()
	for elapsed := time.Duration(0); elapsed < 20*time.Minute; elapsed += 30 * time.Second {
		if bars, message := load(start.Add(elapsed)); bars != 1 || message != "" {
			t.Fatalf("after %s: bars=%d message=%q", elapsed, bars, message)
		}
	}
	quota.ResetClaudeUsageForTest()
	load(start.Add(time.Minute))
	if stub.calls != 1 {
		t.Fatalf("calls=%d, want 1 across polls and a restart", stub.calls)
	}
	load(start.Add(20 * time.Minute))
	if stub.calls != 2 {
		t.Fatalf("calls=%d, want a refresh after expiry", stub.calls)
	}
	if err := os.Remove(claude.UsageCachePath()); err != nil {
		t.Fatal(err)
	}
	load(start.Add(20 * time.Minute))
	if stub.calls != 3 {
		t.Fatalf("calls=%d, want a refresh after a new login", stub.calls)
	}
}

func TestClaudeUsageKeepsBarsWhileUnavailable(t *testing.T) {
	stub, load := newClaudeUsageStub(t)
	start := time.Now()
	load(start)
	limits := stub.usage.RateLimits
	stub.usage.RateLimits = nil
	missing := start.Add(21 * time.Minute)
	if bars, message := load(missing); bars != 1 || message != "" {
		t.Fatalf("bars=%d message=%q, want recent bars without an error", bars, message)
	}
	quota.ResetClaudeUsageForTest()
	load(missing.Add(4 * time.Minute))
	if stub.calls != 2 {
		t.Fatalf("calls=%d, want none during the first wait", stub.calls)
	}
	if bars, message := load(missing.Add(10 * time.Minute)); bars != 1 || !strings.HasPrefix(message, "Usage as of ") {
		t.Fatalf("bars=%d message=%q, want old bars with their time", bars, message)
	}
	load(missing.Add(19 * time.Minute))
	if stub.calls != 3 {
		t.Fatalf("calls=%d, want a longer second wait", stub.calls)
	}
	stub.usage.RateLimits = limits
	if bars, message := load(missing.Add(20 * time.Minute)); bars != 1 || message != "" || stub.calls != 4 {
		t.Fatalf("bars=%d message=%q calls=%d, want recovery", bars, message, stub.calls)
	}
}

func TestClaudeUsageReportsFailuresAndMissingLimits(t *testing.T) {
	stub, load := newClaudeUsageStub(t)
	start := time.Now()
	stub.err = errors.New("no sidecar")
	if bars, message := load(start); bars != 0 || message != "Claude quota unavailable: no sidecar" {
		t.Fatalf("bars=%d message=%q", bars, message)
	}
	stub.err, stub.usage.Available = nil, false
	if bars, message := load(start); bars != 0 || !strings.Contains(message, "no subscription limits") {
		t.Fatalf("bars=%d message=%q", bars, message)
	}
	if stub.calls != 2 {
		t.Fatalf("calls=%d, want an immediate retry after a failure", stub.calls)
	}
}

func TestClaudePlanUsageComesFromSidecar(t *testing.T) {
	status, body := http.StatusOK, `{"subscription_type":"pro","rate_limits_available":true,"rate_limits":{"five_hour":{"utilization":24}}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/usage" || r.Header.Get("Authorization") != "Bearer local" {
			t.Errorf("unexpected request: %s", r.URL)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	got, err := claude.RequestPlanUsageForTest(t.Context(), server.URL+"/v1", "local")
	if err != nil || !got.Available || got.SubscriptionType != "pro" || got.RateLimits["five_hour"] == nil {
		t.Fatalf("usage=%+v err=%v", got, err)
	}
	status, body = http.StatusBadGateway, `{"error":{"message":"Claude usage timed out"}}`
	if _, err := claude.RequestPlanUsageForTest(t.Context(), server.URL+"/v1", "local"); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err=%v", err)
	}
}
