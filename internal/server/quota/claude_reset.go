package quota

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	claudeAPIBaseURL   = "https://api.anthropic.com"
	claudeResetProgram = "cedar_ember"
)

var (
	claudeGrantID   = regexp.MustCompile(`^[a-z0-9_-]{1,40}$`)
	claudeRequestID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	claudeOrgID     = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
)

type claudeResetClaim struct {
	Key   string `json:"key"`
	Grant string `json:"grant"`
}

type claudeResetGrant struct {
	ID               string    `json:"id"`
	Label            string    `json:"label"`
	ResetsLeft       int       `json:"resets_left"`
	EndsAt           time.Time `json:"ends_at"`
	Paused           bool      `json:"paused"`
	UsableNow        bool      `json:"usable_now"`
	UseRequiresLimit *bool     `json:"use_requires_limit"`
}

type claudeResetStatus struct {
	Eligible    bool               `json:"eligible"`
	AtLimit     bool               `json:"at_limit"`
	Grants      []claudeResetGrant `json:"grants"`
	NextGrantID string             `json:"next_grant_id"`
}

func parseClaudeResets(payload any) (claudeResetStatus, bool) {
	var status claudeResetStatus
	block := asMap(mapChild(payload, claudeResetProgram))
	if block == nil {
		return status, false
	}
	data, err := json.Marshal(block)
	if err != nil || json.Unmarshal(data, &status) != nil || !status.Eligible {
		return claudeResetStatus{}, false
	}
	now := time.Now()
	status.Grants = slices.DeleteFunc(status.Grants, func(grant claudeResetGrant) bool {
		return !claudeGrantID.MatchString(grant.ID) || grant.ResetsLeft < 1 || (!grant.EndsAt.IsZero() && !grant.EndsAt.After(now))
	})
	return status, true
}

func (s claudeResetStatus) usable() []claudeResetGrant {
	var grants []claudeResetGrant
	for _, grant := range s.Grants {
		needsLimit := grant.UseRequiresLimit == nil || *grant.UseRequiresLimit
		if grant.UsableNow && !grant.Paused && (s.AtLimit || !needsLimit) {
			grants = append(grants, grant)
		}
	}
	slices.SortStableFunc(grants, func(a, b claudeResetGrant) int {
		if (a.ID == s.NextGrantID) != (b.ID == s.NextGrantID) {
			if a.ID == s.NextGrantID {
				return -1
			}
			return 1
		}
		if a.EndsAt.IsZero() != b.EndsAt.IsZero() {
			if b.EndsAt.IsZero() {
				return -1
			}
			return 1
		}
		return a.EndsAt.Compare(b.EndsAt)
	})
	return grants
}

func claudeNextGrant(payload any) string {
	status, ok := parseClaudeResets(payload)
	if grants := status.usable(); ok && len(grants) > 0 {
		return grants[0].ID
	}
	return ""
}

func quotaBarsFromClaudeResets(payload any) []apiQuotaBar {
	status, ok := parseClaudeResets(payload)
	if !ok {
		return nil
	}
	usable := status.usable()
	available, held := 0, 0
	for _, grant := range usable {
		available += grant.ResetsLeft
	}
	var nearest time.Time
	for _, grant := range status.Grants {
		held += grant.ResetsLeft
		if !grant.EndsAt.IsZero() && (nearest.IsZero() || grant.EndsAt.Before(nearest)) {
			nearest = grant.EndsAt
		}
	}
	detail := fmt.Sprintf("%d available", available)
	if held > available {
		detail += fmt.Sprintf(" · %d not usable now", held-available)
	}
	if !nearest.IsZero() {
		detail += " · nearest expires " + nearest.Local().Format("2006-01-02 15:04") + " (" + formatDuration(int64(time.Until(nearest).Seconds())) + ")"
	}
	if len(usable) > 0 {
		if label := strings.TrimSpace(usable[0].Label); label != "" {
			detail += " · next: " + label
		}
	}
	return []apiQuotaBar{{Label: "Banked resets", Detail: detail, HidePercent: true, AvailableResets: available}}
}

func (c *claudeUsageCache) consumeReset(ctx context.Context, client *http.Client, bearer, key string, now time.Time) (string, error) {
	if !claudeRequestID.MatchString(key) {
		return "", errors.New("invalid idempotency key")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.restore(bearer)
	retry := c.state.Claim != nil && c.state.Claim.Key == key
	if !retry {
		if c.state.Grant == "" {
			if quota := c.loadLocked(ctx, client, bearer, now); quota.Error != "" {
				return "", errors.New(quota.Error)
			}
		}
		if c.state.Grant == "" {
			return "no_credit", nil
		}
		c.state.Claim = &claudeResetClaim{Key: key, Grant: c.state.Grant}
		if err := c.save(); err != nil {
			return "", fmt.Errorf("Claude reset not sent: %w", err)
		}
	}
	result, err := claimClaudeReset(ctx, client, bearer, *c.state.Claim)
	if err != nil {
		return "", err
	}
	code := ""
	switch result {
	case "reset":
		code = "reset"
	case "already_used":
		code = "no_credit"
		if retry {
			code = "already_redeemed"
		}
	case "not_limited":
		code = "nothing_to_reset"
	case "cooldown":
		err = errors.New("Claude reset: another reset was used recently; nothing was used, try again later")
	case "ineligible":
		err = errors.New("Claude reset: this reset is no longer available; nothing was used")
	default:
		return "", errors.New("Claude could not confirm the reset; try again in a minute")
	}
	c.state.Claim, c.state.Grant, c.state.Bars, c.state.FetchedAt = nil, "", nil, time.Time{}
	_ = c.save()
	return code, err
}

func claimClaudeReset(ctx context.Context, client *http.Client, bearer string, claim claudeResetClaim) (string, error) {
	var profile struct {
		Organization struct {
			UUID string `json:"uuid"`
		} `json:"organization"`
	}
	if err := claudeAccountJSON(ctx, client, http.MethodGet, "/api/oauth/profile", bearer, nil, &profile); err != nil {
		return "", err
	}
	if !claudeOrgID.MatchString(profile.Organization.UUID) {
		return "", errors.New("Claude reset: the login has no organization")
	}
	body, err := json.Marshal(map[string]string{"program": claudeResetProgram, "grant_id": claim.Grant, "request_id": claim.Key})
	if err != nil {
		return "", err
	}
	var answer struct {
		Result string `json:"result"`
	}
	err = claudeAccountJSON(ctx, client, http.MethodPost, "/api/organizations/"+profile.Organization.UUID+"/reset_rate_limits", bearer, body, &answer)
	return answer.Result, err
}

func claudeAccountJSON(ctx context.Context, client *http.Client, method, path, bearer string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, claudeAPIBaseURL+path, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", quotaUserAgent("claude"))
	for name, value := range claudeQuotaHeaders(bearer) {
		req.Header.Set(name, value)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Claude reset: %s", quotaErrorFromBody(resp.Status, data))
	}
	return json.Unmarshal(data, out)
}

func ConsumeClaudeResetForTest(ctx context.Context, client *http.Client, bearer, key string, now time.Time) (string, error) {
	return claudeUsage.consumeReset(ctx, client, bearer, key, now)
}
