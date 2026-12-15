package updater

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

type RateLimitError struct{ Reset time.Time }

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("GitHub API rate limit reached; Solomon checks again after %s", e.Reset.Local().Format("15:04"))
}

func RateLimitedUntil(err error) (time.Time, bool) {
	var limited *RateLimitError
	if errors.As(err, &limited) {
		return limited.Reset, true
	}
	return time.Time{}, false
}

var rateLimit struct {
	sync.Mutex
	until time.Time
}

func rateLimitPath() string {
	home, err := paths.SolomonHome()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "run", "github-rate-limit")
}

func githubAPIGate() error {
	rateLimit.Lock()
	defer rateLimit.Unlock()
	if path := rateLimitPath(); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			if unix, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64); err == nil && time.Unix(unix, 0).After(rateLimit.until) {
				rateLimit.until = time.Unix(unix, 0)
			}
		}
	}
	if time.Now().Before(rateLimit.until) {
		return &RateLimitError{Reset: rateLimit.until}
	}
	return nil
}

func observeRateLimit(resp *http.Response) error {
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusTooManyRequests {
		return nil
	}
	var reset time.Time
	if seconds, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && seconds > 0 {
		reset = time.Now().Add(time.Duration(seconds) * time.Second)
	} else if strings.TrimSpace(resp.Header.Get("X-RateLimit-Remaining")) == "0" {
		if unix, err := strconv.ParseInt(strings.TrimSpace(resp.Header.Get("X-RateLimit-Reset")), 10, 64); err == nil {
			reset = time.Unix(unix, 0)
		}
	}
	if reset.IsZero() {
		return nil
	}
	reset = reset.Add(5 * time.Second)
	rateLimit.Lock()
	defer rateLimit.Unlock()
	if reset.After(rateLimit.until) {
		rateLimit.until = reset
		if path := rateLimitPath(); path != "" && os.MkdirAll(filepath.Dir(path), 0o700) == nil {
			_ = os.WriteFile(path, []byte(strconv.FormatInt(reset.Unix(), 10)), 0o600)
		}
	}
	return &RateLimitError{Reset: rateLimit.until}
}

func ResetRateLimitForTest() {
	rateLimit.Lock()
	defer rateLimit.Unlock()
	rateLimit.until = time.Time{}
	if path := rateLimitPath(); path != "" {
		_ = os.Remove(path)
	}
}
