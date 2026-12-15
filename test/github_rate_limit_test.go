package test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func rateLimitedReleaseAPI(t *testing.T, headers map[string]string, status int) (*atomic.Int32, func()) {
	t.Helper()
	home := t.TempDir()
	setSolomonHome(t, home)
	updater.ResetRateLimitForTest()
	t.Cleanup(updater.ResetRateLimitForTest)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		for key, value := range headers {
			w.Header().Set(key, value)
		}
		w.WriteHeader(status)
	}))
	restore := updater.SetLatestReleaseAPIURL(server.URL)
	return &calls, func() { restore(); server.Close() }
}

func TestGitHubRateLimitWaitsForReset(t *testing.T) {
	reset := time.Now().Add(time.Hour).Truncate(time.Second)
	calls, done := rateLimitedReleaseAPI(t, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": strconv.FormatInt(reset.Unix(), 10)}, http.StatusForbidden)
	defer done()
	result := updater.Check(context.Background(), "v2026.1.0")
	until, limited := updater.RateLimitedUntil(result.Err)
	if !limited || until.Before(reset) || until.After(reset.Add(time.Minute)) {
		t.Fatalf("rate limit not reported: %v", result.Err)
	}
	if _, _, err := updater.CurrentSignedManifest(context.Background()); err == nil {
		t.Fatal("signed manifest fetched during the rate limit")
	} else if _, limited := updater.RateLimitedUntil(err); !limited {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("GitHub API called %d times during the rate limit", calls.Load())
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("SOLOMON_HOME"), "run", "github-rate-limit")); err != nil {
		t.Fatal("rate limit not shared with other Solomon processes", err)
	}
}

func TestGitHubRateLimitHonorsRetryAfterAcrossProcesses(t *testing.T) {
	calls, done := rateLimitedReleaseAPI(t, map[string]string{"Retry-After": "120"}, http.StatusTooManyRequests)
	defer done()
	if _, limited := updater.RateLimitedUntil(updater.Check(context.Background(), "v2026.1.0").Err); !limited {
		t.Fatal("Retry-After ignored")
	}
	path := filepath.Join(os.Getenv("SOLOMON_HOME"), "run", "github-rate-limit")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	updater.ResetRateLimitForTest()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, limited := updater.RateLimitedUntil(updater.Check(context.Background(), "v2026.1.0").Err); !limited || calls.Load() != 1 {
		t.Fatalf("persisted rate limit ignored: %d calls", calls.Load())
	}
}

func TestGitHubForbiddenWithoutRateLimitIsNotDeferred(t *testing.T) {
	calls, done := rateLimitedReleaseAPI(t, nil, http.StatusForbidden)
	defer done()
	for range 2 {
		result := updater.Check(context.Background(), "v2026.1.0")
		if _, limited := updater.RateLimitedUntil(result.Err); limited || result.Err == nil {
			t.Fatal(result.Err)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("calls %d", calls.Load())
	}
}
