package test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/quota"
)

type claudeUsageStub struct {
	calls      int
	status     int
	retryAfter string
}

func (s *claudeUsageStub) RoundTrip(req *http.Request) (*http.Response, error) {
	s.calls++
	body := `{"five_hour":{"utilization":8}}`
	header := http.Header{}
	if s.status != http.StatusOK {
		body = `{"error":{"type":"rate_limit_error","message":"Rate limited. Please try again later."}}`
		header.Set("Retry-After", s.retryAfter)
	}
	return &http.Response{StatusCode: s.status, Status: http.StatusText(s.status), Header: header, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func newClaudeUsageStub(t *testing.T, status int) (*claudeUsageStub, func(bearer string, now time.Time) (int, string)) {
	t.Helper()
	setSolomonHome(t, t.TempDir())
	quota.ResetClaudeUsageForTest()
	t.Cleanup(quota.ResetClaudeUsageForTest)
	stub := &claudeUsageStub{status: status}
	client := &http.Client{Transport: stub}
	return stub, func(bearer string, now time.Time) (int, string) {
		bars, message := quota.ClaudeUsageForTest(context.Background(), client, bearer, now)
		return len(bars), message
	}
}

func TestClaudeUsageIsCachedBetweenPolls(t *testing.T) {
	stub, load := newClaudeUsageStub(t, http.StatusOK)
	start := time.Now()
	for elapsed := time.Duration(0); elapsed < 20*time.Minute; elapsed += 30 * time.Second {
		if bars, message := load("a", start.Add(elapsed)); bars != 1 || message != "" {
			t.Fatalf("after %s: bars=%d message=%q", elapsed, bars, message)
		}
	}
	quota.ResetClaudeUsageForTest()
	load("a", start.Add(time.Minute))
	if stub.calls != 1 {
		t.Fatalf("calls=%d, want 1 across polls and a restart", stub.calls)
	}
	load("a", start.Add(20*time.Minute))
	load("b", start.Add(20*time.Minute))
	if stub.calls != 3 {
		t.Fatalf("calls=%d, want a refresh after expiry and for another token", stub.calls)
	}
}

func TestClaudeUsageKeepsBarsWhileRateLimited(t *testing.T) {
	stub, load := newClaudeUsageStub(t, http.StatusOK)
	start := time.Now()
	load("a", start)
	stub.status, stub.retryAfter = http.StatusTooManyRequests, "1800"
	limited := start.Add(21 * time.Minute)
	if bars, message := load("a", limited); bars != 1 || message != "" {
		t.Fatalf("bars=%d message=%q, want recent bars without an error", bars, message)
	}
	quota.ResetClaudeUsageForTest()
	if bars, message := load("a", limited.Add(29*time.Minute)); bars != 1 || !strings.HasPrefix(message, "Usage as of ") {
		t.Fatalf("bars=%d message=%q, want old bars with their time", bars, message)
	}
	if stub.calls != 2 {
		t.Fatalf("calls=%d, want none before Retry-After", stub.calls)
	}
	stub.status = http.StatusOK
	if bars, message := load("a", limited.Add(30*time.Minute)); bars != 1 || message != "" || stub.calls != 3 {
		t.Fatalf("bars=%d message=%q calls=%d, want recovery", bars, message, stub.calls)
	}
}

func TestClaudeUsageBacksOffWithoutRetryAfter(t *testing.T) {
	stub, load := newClaudeUsageStub(t, http.StatusTooManyRequests)
	stub.retryAfter = "0"
	start := time.Now()
	if bars, message := load("a", start); bars != 0 || !strings.HasPrefix(message, "Claude is limiting usage checks.") {
		t.Fatalf("bars=%d message=%q", bars, message)
	}
	load("a", start.Add(19*time.Minute))
	load("a", start.Add(20*time.Minute))
	load("a", start.Add(59*time.Minute))
	if stub.calls != 2 {
		t.Fatalf("calls=%d, want waits of 20 then 40 minutes", stub.calls)
	}
	load("a", start.Add(60*time.Minute))
	if stub.calls != 3 {
		t.Fatalf("calls=%d, want a retry after the second wait", stub.calls)
	}
}
