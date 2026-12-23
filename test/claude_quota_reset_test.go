package test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/claude"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/quota"
)

const claudeResetKey = "11111111-2222-4333-8444-555555555555"

type claudeResetStub struct {
	t       *testing.T
	block   string
	answers []string
	usage   int
	claims  []map[string]string
}

func (s *claudeResetStub) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.HasPrefix(r.Header.Get("User-Agent"), "claude-cli/") || r.Header.Get("Authorization") != "Bearer fixture" {
		s.t.Fatalf("unexpected identity: %v", r.Header)
	}
	status, body := http.StatusOK, ""
	switch r.Method + " " + r.URL.RequestURI() {
	case "GET /api/oauth/usage?cedar_ember=1&skip_spend=1":
		s.usage++
		body = `{"five_hour":{"utilization":8},"cedar_ember":` + s.block + `}`
	case "GET /api/oauth/profile":
		body = `{"organization":{"uuid":"org-1"}}`
	case "POST /api/organizations/org-1/reset_rate_limits":
		var claim map[string]string
		if err := json.NewDecoder(r.Body).Decode(&claim); err != nil {
			s.t.Fatal(err)
		}
		s.claims = append(s.claims, claim)
		body, s.answers = s.answers[0], s.answers[1:]
		if body == "" {
			status, body = http.StatusBadGateway, `{"error":"lost"}`
		}
	default:
		s.t.Fatalf("unexpected request: %s %s", r.Method, r.URL)
	}
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func newClaudeResetStub(t *testing.T, block string, answers ...string) (*claudeResetStub, *http.Client) {
	t.Helper()
	setSolomonHome(t, t.TempDir())
	quota.ResetClaudeUsageForTest()
	t.Cleanup(quota.ResetClaudeUsageForTest)
	stub := &claudeResetStub{t: t, block: block, answers: answers}
	return stub, &http.Client{Transport: stub}
}

const claudeResetBlock = `{"eligible":true,"at_limit":false,"next_grant_id":"full","grants":[
	{"id":"early","label":"Early","resets_left":1,"ends_at":"2099-01-01T00:00:00Z","usable_now":true,"use_requires_limit":false},
	{"id":"full","label":"Full reset","resets_left":2,"ends_at":"2099-02-01T00:00:00+00:00","usable_now":true,"use_requires_limit":false},
	{"id":"limit-only","resets_left":1,"usable_now":true},
	{"id":"paused","resets_left":1,"usable_now":true,"use_requires_limit":false,"paused":true},
	{"id":"expired","resets_left":1,"ends_at":"2020-01-01T00:00:00Z","usable_now":true,"use_requires_limit":false}]}`

func TestClaudeBankedResetAvailability(t *testing.T) {
	for _, test := range []struct {
		name, block, detail string
		available           int
		shown               bool
	}{
		{"usable", claudeResetBlock, "nearest expires ", 3, true},
		{"none", `{"eligible":true,"grants":[]}`, "", 0, true},
		{"ineligible", `{"eligible":false,"ineligible_reason":"surface","grants":[]}`, "", 0, false},
		{"malformed", `{"eligible":true,"grants":"none"}`, "", 0, false},
		{"missing", `null`, "", 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var payload any
			if err := json.Unmarshal([]byte(`{"five_hour":{"utilization":8},"cedar_ember":`+test.block+`}`), &payload); err != nil {
				t.Fatal(err)
			}
			bars := quota.QuotaBarsForTest(payload, "claude")
			if !test.shown {
				if len(bars) != 1 {
					t.Fatalf("unexpected bars: %#v", bars)
				}
				return
			}
			if len(bars) != 2 || bars[1].Label != "Banked resets" || bars[1].AvailableResets != test.available || !strings.HasPrefix(bars[1].Detail, test.detail) || strings.Contains(bars[1].Detail, "Full reset") || strings.HasSuffix(bars[1].Detail, " · 2 not usable now") != (test.available > 0) {
				t.Fatalf("unexpected bars: %#v", bars)
			}
			var expires int64
			if test.available > 0 {
				expires = time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
			}
			if bars[1].ExpiresAt != expires {
				t.Fatalf("ExpiresAt = %d, want %d", bars[1].ExpiresAt, expires)
			}
		})
	}
}

func TestClaudeBankedResetOutcomes(t *testing.T) {
	for result, want := range map[string]string{"reset": "reset", "already_used": "no_credit", "not_limited": "nothing_to_reset", "cooldown": "", "ineligible": "", "unavailable": "", "unexpected": ""} {
		t.Run(result, func(t *testing.T) {
			stub, client := newClaudeResetStub(t, claudeResetBlock, `{"result":"`+result+`"}`)
			got, err := quota.ConsumeClaudeResetForTest(context.Background(), client, "fixture", claudeResetKey, time.Now())
			if got != want || (err != nil) != (want == "") {
				t.Fatalf("got %q, %v", got, err)
			}
			if len(stub.claims) != 1 || len(stub.claims[0]) != 3 || stub.claims[0]["program"] != "cedar_ember" || stub.claims[0]["grant_id"] != "full" || stub.claims[0]["request_id"] != claudeResetKey {
				t.Fatalf("unexpected claims: %v", stub.claims)
			}
		})
	}
}

func TestClaudeBankedResetRetryKeepsGrantAndRefreshesUsage(t *testing.T) {
	stub, client := newClaudeResetStub(t, claudeResetBlock, "", `{"result":"already_used"}`)
	start := time.Now()
	if _, err := quota.ConsumeClaudeResetForTest(context.Background(), client, "fixture", claudeResetKey, start); err == nil {
		t.Fatal("accepted a lost answer")
	}
	stub.block = strings.Replace(claudeResetBlock, `"next_grant_id":"full"`, `"next_grant_id":"early"`, 1)
	later := start.Add(6 * time.Minute)
	quota.ClaudeResetsForTest(context.Background(), client, "fixture", later)
	quota.ResetClaudeUsageForTest()
	got, err := quota.ConsumeClaudeResetForTest(context.Background(), client, "fixture", claudeResetKey, later)
	if err != nil || got != "already_redeemed" {
		t.Fatalf("got %q, %v", got, err)
	}
	if len(stub.claims) != 2 || stub.claims[1]["grant_id"] != "full" || stub.claims[1]["request_id"] != claudeResetKey {
		t.Fatalf("retry changed the claim: %v", stub.claims)
	}
	reads := stub.usage
	quota.ClaudeResetsForTest(context.Background(), client, "fixture", later)
	if stub.usage != reads+1 {
		t.Fatal("usage was not refreshed after the reset")
	}
}

func TestClaudeBankedResetClearsCachedUsage(t *testing.T) {
	_, client := newClaudeResetStub(t, claudeResetBlock, `{"result":"reset"}`)
	reads := 0
	read := func(context.Context) (claude.PlanUsage, error) {
		reads++
		return claude.PlanUsage{Available: true, RateLimits: map[string]any{"five_hour": map[string]any{"utilization": 100.0}}}, nil
	}
	now := time.Now()
	quota.ClaudeUsageForTest(t.Context(), read, now)
	if _, err := quota.ConsumeClaudeResetForTest(t.Context(), client, "fixture", claudeResetKey, now); err != nil {
		t.Fatal(err)
	}
	quota.ClaudeUsageForTest(t.Context(), read, now)
	if reads != 2 {
		t.Fatalf("reads=%d, want fresh usage after the reset", reads)
	}
}

func TestClaudeBankedResetChecksHonorRetryAfter(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	quota.ResetClaudeUsageForTest()
	t.Cleanup(quota.ResetClaudeUsageForTest)
	limits := &claudeResetLimitStub{retryAfter: "1800"}
	client := &http.Client{Transport: limits}
	start := time.Now()
	if _, err := quota.ClaudeResetsForTest(t.Context(), client, "fixture", start); err == nil || !strings.Contains(err.Error(), "first check after") {
		t.Fatalf("err=%v", err)
	}
	quota.ClaudeResetsForTest(t.Context(), client, "fixture", start.Add(29*time.Minute))
	if limits.calls != 1 {
		t.Fatalf("calls=%d, want none before Retry-After", limits.calls)
	}
	limits.retryAfter = "0"
	quota.ClaudeResetsForTest(t.Context(), client, "fixture", start.Add(30*time.Minute))
	quota.ClaudeResetsForTest(t.Context(), client, "fixture", start.Add(69*time.Minute))
	if limits.calls != 2 {
		t.Fatalf("calls=%d, want a second wait of 40 minutes", limits.calls)
	}
}

type claudeResetLimitStub struct {
	calls      int
	retryAfter string
}

func (s *claudeResetLimitStub) RoundTrip(r *http.Request) (*http.Response, error) {
	s.calls++
	return &http.Response{StatusCode: http.StatusTooManyRequests, Header: http.Header{"Retry-After": {s.retryAfter}}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
}

func TestClaudeBankedResetWithoutCreditSendsNoClaim(t *testing.T) {
	stub, client := newClaudeResetStub(t, `{"eligible":true,"grants":[]}`)
	got, err := quota.ConsumeClaudeResetForTest(context.Background(), client, "fixture", claudeResetKey, time.Now())
	if err != nil || got != "no_credit" || len(stub.claims) != 0 {
		t.Fatalf("got %q, %v, claims %v", got, err, stub.claims)
	}
}

func TestClaudeBankedResetCheckStaysApartFromUsage(t *testing.T) {
	stub, client := newClaudeResetStub(t, claudeResetBlock)
	start := time.Now()
	read := func(context.Context) (claude.PlanUsage, error) {
		return claude.PlanUsage{Available: true, RateLimits: map[string]any{"five_hour": map[string]any{"utilization": 8.0}}}, nil
	}
	quota.ClaudeUsageForTest(t.Context(), read, start)
	if _, err := quota.ClaudeResetsForTest(t.Context(), client, "fixture", start); err == nil || !strings.Contains(err.Error(), "first check after") || stub.usage != 0 {
		t.Fatalf("err=%v checks=%d, want the first check to wait", err, stub.usage)
	}
	if bars, err := quota.ClaudeResetsForTest(t.Context(), client, "fixture", start.Add(5*time.Minute)); err != nil || len(bars) != 1 || bars[0].AvailableResets != 3 {
		t.Fatalf("bars=%+v err=%v", bars, err)
	}
	later := start.Add(40 * time.Minute)
	quota.ClaudeUsageForTest(t.Context(), read, later)
	quota.ResetClaudeUsageForTest()
	quota.ClaudeUsageForTest(t.Context(), read, later)
	if bars, err := quota.ClaudeResetsForTest(t.Context(), client, "fixture", later); err != nil || len(bars) != 1 || stub.usage != 1 {
		t.Fatalf("bars=%+v err=%v checks=%d, want the last known resets", bars, err, stub.usage)
	}
	quota.ClaudeResetsForTest(t.Context(), client, "fixture", later.Add(5*time.Minute))
	if stub.usage != 2 {
		t.Fatalf("checks=%d, want a refresh after the gap", stub.usage)
	}
}
