package announced

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	author       = "thsottiaux"
	userAgent    = "quota-reset-monitor/1.0"
	maxBodyBytes = 4 << 20
)

type Source struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type schedule struct {
	source Source
	post   string
	at     time.Time
	from   time.Time
	until  time.Time
}

type tracker struct {
	source   Source
	endpoint string
	parse    func([]byte) (*schedule, error)
}

type confirmer struct {
	source   Source
	confirms func(ctx context.Context, client *http.Client, post string) bool
}

var trackers = []tracker{
	{Source{"codex-resets.com", "https://codex-resets.com/"}, "https://codex-resets.com/api/v1/status", parseCodexResets},
	{Source{"didcodexreset.com", "https://didcodexreset.com/"}, "https://didcodexreset.com/openapi/v1/status", parseDidCodexReset},
	{Source{"GPT Resets", "https://gpt-resets.com/"}, "https://gpt-resets.com/api/v1/status", parseGPTResets},
}

var confirmers = []confirmer{
	{Source{"codex-reset.com", "https://codex-reset.com/"}, confirmCodexReset},
	{Source{"tokenusage.dev", "https://tokenusage.dev/resets"}, confirmTokenUsage},
	{Source{"X", "https://x.com/" + author}, confirmX},
}

func parseCodexResets(body []byte) (*schedule, error) {
	var payload struct {
		Data *struct {
			Scheduled *struct {
				ID           string     `json:"id"`
				ResetType    string     `json:"reset_type"`
				ScheduledFor *time.Time `json:"scheduled_for"`
			} `json:"scheduled_reset"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	if payload.Data == nil {
		return nil, fmt.Errorf("status data missing")
	}
	next := payload.Data.Scheduled
	if next == nil || next.ResetType != "regular" {
		return nil, nil
	}
	return exactSchedule(next.ID, next.ScheduledFor), nil
}

func parseGPTResets(body []byte) (*schedule, error) {
	var payload struct {
		Data *struct {
			Scheduled *struct {
				TweetID      string     `json:"tweet_id"`
				ResetType    string     `json:"reset_type"`
				ScheduledFor *time.Time `json:"scheduled_for"`
			} `json:"scheduled_reset"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	if payload.Data == nil {
		return nil, fmt.Errorf("status data missing")
	}
	next := payload.Data.Scheduled
	if next == nil || next.ResetType != "full" {
		return nil, nil
	}
	return exactSchedule(next.TweetID, next.ScheduledFor), nil
}

func parseDidCodexReset(body []byte) (*schedule, error) {
	var payload struct {
		Data *struct {
			Next *struct {
				ResetType    string     `json:"resetType"`
				EffectiveAt  *time.Time `json:"effectiveAt"`
				Precision    string     `json:"schedulePrecision"`
				TimingSource string     `json:"scheduleTimingSource"`
				Window       *struct {
					StartAt time.Time `json:"startAt"`
					EndAt   time.Time `json:"endAt"`
				} `json:"scheduleWindow"`
				Scope struct {
					Plans []string `json:"plans"`
				} `json:"scope"`
				Source struct {
					PostID string `json:"postId"`
				} `json:"source"`
			} `json:"nextScheduled"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	if payload.Data == nil {
		return nil, fmt.Errorf("status data missing")
	}
	next := payload.Data.Next
	if next == nil || (next.ResetType != "global" && next.ResetType != "global_and_banked") {
		return nil, nil
	}
	found := exactSchedule(next.Source.PostID, nil)
	if next.TimingSource == "fallback" || !coversEveryPlan(next.Scope.Plans) {
		return found, nil
	}
	if next.Precision == "datetime" && next.EffectiveAt != nil {
		found.at = *next.EffectiveAt
	} else if next.Precision == "date" && next.Window != nil && next.Window.EndAt.After(next.Window.StartAt) {
		found.from, found.until = next.Window.StartAt, next.Window.EndAt
	}
	return found, nil
}

func coversEveryPlan(plans []string) bool {
	return len(plans) == 0 || slices.Contains(plans, "all") || slices.Contains(plans, "unknown") ||
		(slices.Contains(plans, "plus") && slices.Contains(plans, "pro"))
}

func exactSchedule(post string, at *time.Time) *schedule {
	if _, err := strconv.ParseUint(post, 10, 64); err != nil {
		post = ""
	}
	found := &schedule{post: post}
	if at != nil {
		found.at = *at
	}
	return found
}

func confirmCodexReset(ctx context.Context, client *http.Client, post string) bool {
	var feed struct {
		Profile struct {
			Handle string `json:"handle"`
		} `json:"profile"`
		Tweets []struct {
			ID string `json:"id"`
		} `json:"tweets"`
	}
	if getJSON(ctx, client, "https://codex-reset.com/api/feed", &feed) != nil || !strings.EqualFold(feed.Profile.Handle, author) {
		return false
	}
	for _, tweet := range feed.Tweets {
		if tweet.ID == post {
			return true
		}
	}
	return false
}

func confirmTokenUsage(ctx context.Context, client *http.Client, post string) bool {
	var history struct {
		Resets []struct {
			PostID string `json:"postId"`
		} `json:"resets"`
	}
	if getJSON(ctx, client, "https://tokenusage.dev/api/resets", &history) != nil {
		return false
	}
	for _, reset := range history.Resets {
		if reset.PostID == post {
			return true
		}
	}
	return false
}

func confirmX(ctx context.Context, client *http.Client, post string) bool {
	var embed struct {
		AuthorURL string `json:"author_url"`
	}
	query := url.Values{"omit_script": {"1"}, "url": {postURL(post)}}
	if getJSON(ctx, client, "https://publish.x.com/oembed?"+query.Encode(), &embed) != nil {
		return false
	}
	return strings.EqualFold(embed.AuthorURL, "https://x.com/"+author) || strings.EqualFold(embed.AuthorURL, "https://twitter.com/"+author)
}

func postURL(post string) string {
	return "https://x.com/" + author + "/status/" + post
}

func getJSON(ctx context.Context, client *http.Client, endpoint string, out any) error {
	body, err := get(ctx, client, endpoint)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

func get(ctx context.Context, client *http.Client, endpoint string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", endpoint, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
}
