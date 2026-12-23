package announced

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

const (
	StatusTime     = "time"
	StatusDay      = "day"
	StatusReported = "reported"

	agreement        = time.Hour
	undatedLifetime  = 48 * time.Hour
	snowflakeEpochMS = 1288834974657
)

type Reset struct {
	Status      string   `json:"status"`
	At          int64    `json:"at"`
	AnnouncedAt int64    `json:"announcedAt,omitempty"`
	URL         string   `json:"url,omitempty"`
	Sources     []Source `json:"sources"`
}

func Fetch(ctx context.Context, client *http.Client, now time.Time) (reset *Reset, answered bool) {
	found := make([]*schedule, len(trackers))
	replied := make([]bool, len(trackers))
	var wait sync.WaitGroup
	for i, tracker := range trackers {
		wait.Go(func() {
			body, err := get(ctx, client, tracker.endpoint)
			if err != nil {
				return
			}
			next, err := tracker.parse(body)
			if err != nil {
				return
			}
			replied[i] = true
			if next != nil {
				next.source = tracker.source
				found[i] = next
			}
		})
	}
	wait.Wait()

	var schedules []schedule
	for _, next := range found {
		if next != nil && next.deadline(now).After(now) {
			schedules = append(schedules, *next)
		}
	}
	if len(schedules) == 0 {
		return nil, slices.Contains(replied, true)
	}
	return resolve(schedules, confirm(ctx, client, schedules), now), true
}

func confirm(ctx context.Context, client *http.Client, schedules []schedule) map[string][]Source {
	var posts []string
	for _, next := range schedules {
		if next.post != "" && !slices.Contains(posts, next.post) {
			posts = append(posts, next.post)
		}
	}
	results := make([]bool, len(posts)*len(confirmers))
	var wait sync.WaitGroup
	for i := range results {
		wait.Go(func() {
			results[i] = confirmers[i%len(confirmers)].confirms(ctx, client, posts[i/len(confirmers)])
		})
	}
	wait.Wait()
	confirmed := map[string][]Source{}
	for i, ok := range results {
		if ok {
			post := posts[i/len(confirmers)]
			confirmed[post] = append(confirmed[post], confirmers[i%len(confirmers)].source)
		}
	}
	return confirmed
}

func resolve(schedules []schedule, confirmed map[string][]Source, now time.Time) *Reset {
	if group := agreeing(schedules); len(group) >= 2 && confirmedPost(group, confirmed) != "" {
		return describe(StatusTime, group[(len(group)-1)/2].at, group, confirmed)
	}
	if until := agreedDay(schedules); !until.IsZero() && confirmedPost(schedules, confirmed) != "" {
		return describe(StatusDay, until, schedules, confirmed)
	}
	var latest time.Time
	for _, next := range schedules {
		if deadline := next.deadline(now); deadline.After(latest) {
			latest = deadline
		}
	}
	return describe(StatusReported, latest, schedules, confirmed)
}

func agreeing(schedules []schedule) []schedule {
	var best []schedule
	for _, center := range schedules {
		var group []schedule
		for _, other := range schedules {
			if !center.at.IsZero() && !other.at.IsZero() && center.at.Sub(other.at).Abs() <= agreement {
				group = append(group, other)
			}
		}
		if len(group) > len(best) {
			best = group
		}
	}
	slices.SortStableFunc(best, func(a, b schedule) int { return a.at.Compare(b.at) })
	return best
}

func agreedDay(schedules []schedule) time.Time {
	var day *schedule
	for i := range schedules {
		if !schedules[i].until.IsZero() {
			day = &schedules[i]
		}
	}
	if day == nil || len(schedules) < 2 {
		return time.Time{}
	}
	for _, other := range schedules {
		if !other.at.IsZero() && (other.at.Before(day.from) || other.at.After(day.until)) {
			return time.Time{}
		}
	}
	return day.until
}

func confirmedPost(schedules []schedule, confirmed map[string][]Source) string {
	for _, next := range schedules {
		if len(confirmed[next.post]) > 0 {
			return next.post
		}
	}
	return ""
}

func describe(status string, at time.Time, schedules []schedule, confirmed map[string][]Source) *Reset {
	reset := &Reset{Status: status, At: at.UnixMilli()}
	post := confirmedPost(schedules, confirmed)
	if post != "" {
		reset.URL = postURL(post)
		reset.AnnouncedAt = postedAt(post).UnixMilli()
	}
	for _, next := range schedules {
		reset.Sources = append(reset.Sources, next.source)
	}
	reset.Sources = append(reset.Sources, confirmed[post]...)
	return reset
}

func (s schedule) deadline(now time.Time) time.Time {
	switch {
	case !s.at.IsZero():
		return s.at
	case !s.until.IsZero():
		return s.until
	case s.post != "":
		return postedAt(s.post).Add(undatedLifetime)
	default:
		return now.Add(undatedLifetime)
	}
}

func postedAt(post string) time.Time {
	id, err := strconv.ParseUint(post, 10, 63)
	if err != nil {
		return time.Time{}
	}
	return time.UnixMilli(int64(id>>22) + snowflakeEpochMS)
}
