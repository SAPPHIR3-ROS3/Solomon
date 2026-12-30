package llm

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
)

var ErrCircuitOpen = errors.New("provider temporarily unavailable")

func HostKeyFromBaseURL(baseURL string) string {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return ""
	}
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" {
		return strings.TrimSuffix(strings.TrimPrefix(baseURL, "https://"), "/")
	}
	return u.Host
}

func BackoffDelay(policy config.APIResiliencePolicy, attempt int, retryAfter time.Duration) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	exp := policy.BaseDelay
	for i := 1; i < attempt; i++ {
		exp *= 2
		if exp >= policy.MaxDelay {
			exp = policy.MaxDelay
			break
		}
	}
	if exp > policy.MaxDelay {
		exp = policy.MaxDelay
	}
	wait := exp
	if retryAfter > wait {
		wait = retryAfter
	}
	if wait > policy.MaxDelay {
		wait = policy.MaxDelay
	}
	if !policy.Jitter {
		return wait
	}
	j := wait / 2
	if j <= 0 {
		return wait
	}
	return wait/2 + time.Duration(rand.Int63n(int64(j+1)))
}

type CircuitRegistry struct {
	mu   sync.Mutex
	open map[string]time.Time
}

func NewCircuitRegistry() *CircuitRegistry {
	return &CircuitRegistry{open: make(map[string]time.Time)}
}

var defaultCircuits = NewCircuitRegistry()

func (c *CircuitRegistry) IsOpen(hostKey string) bool {
	if c == nil || hostKey == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	until, ok := c.open[hostKey]
	if !ok {
		return false
	}
	if time.Now().Before(until) {
		return true
	}
	delete(c.open, hostKey)
	return false
}

func (c *CircuitRegistry) Trip(hostKey string, openFor time.Duration) {
	if c == nil || hostKey == "" || openFor <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.open[hostKey] = time.Now().Add(openFor)
}

func (c *CircuitRegistry) Reset(hostKey string) {
	if c == nil || hostKey == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.open, hostKey)
}

func NewResilientHTTPClient(policy config.APIResiliencePolicy) *http.Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout: policy.ConnectTimeout,
		}).DialContext,
		ResponseHeaderTimeout: policy.ConnectTimeout,
	}
	routeTransport := networkhttp.New(transport)
	if policy.MaxRetries > 1 {
		routeTransport = networkhttp.NewRetrying(transport)
	}
	return &http.Client{
		Transport: &networkhttp.IdleTransport{Transport: routeTransport, Limit: policy.StreamIdleTimeout},
		Timeout:   0,
	}
}

func logAPIRetry(hostKey, protocol string, attempt, max int, status int, wait time.Duration, err error, trace *apiHTTPTrace) {
	params := map[string]any{
		"provider_host": hostKey,
		"protocol":      protocol,
		"attempt":       attempt,
		"max_retries":   max,
		"status_code":   status,
		"retryable":     true,
		"wait_ms":       wait.Milliseconds(),
		"err":           err.Error(),
	}
	trace.addFields(params)
	logging.Log(logging.WARNING_LOG_LEVEL, "LLM API retry", logging.LogOptions{Params: params})
}

func logAPIFailure(hostKey, protocol string, attempt, max int, status int, err error, trace *apiHTTPTrace) {
	if errors.Is(err, context.Canceled) {
		return
	}
	params := map[string]any{
		"provider_host": hostKey,
		"protocol":      protocol,
		"attempt":       attempt,
		"max_retries":   max,
		"status_code":   status,
		"retryable":     false,
	}
	var diagnostic interface{ DiagnosticFields() map[string]any }
	if errors.As(err, &diagnostic) {
		for key, value := range diagnostic.DiagnosticFields() {
			params[key] = value
		}
	}
	trace.addFields(params)
	LogRequestFailure("LLM API request failed", err, params)
}

func LogRequestFailure(event string, err error, params map[string]any) {
	if params == nil {
		params = make(map[string]any)
	}
	params["err"] = err.Error()
	if _, reset, limited := RateLimitDetails(err, time.Now()); limited && !reset.IsZero() {
		params["reset_at"] = reset
		logging.Diagnostic(event, params)
		return
	}
	logging.Log(logging.ERROR_LOG_LEVEL, event, logging.LogOptions{Params: params, CallerSkip: 1})
}

func RetryMessage(attempt, max int, err error, wait time.Duration) string {
	if WaitingForNetwork(err) {
		return "No internet connection, continuing as soon as it returns..."
	}
	detail := RetryReason(err)
	next := attempt + 1
	if next > max {
		next = max
	}
	ws := wait.Round(100 * time.Millisecond).String()
	return fmt.Sprintf("API error (%s), retrying turn %d/%d in %s...", detail, next, max, ws)
}

func logCircuitTrip(hostKey string, openFor time.Duration) {
	logging.Log(logging.ERROR_LOG_LEVEL, "LLM API circuit open", logging.LogOptions{Params: map[string]any{
		"provider_host":   hostKey,
		"circuit_open_ms": openFor.Milliseconds(),
	}})
}
