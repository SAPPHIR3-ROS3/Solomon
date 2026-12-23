package test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/quota/announced"
)

const announcedPost = "2134162240869916889"

var announcedNow = time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)

type announcedAnswers struct {
	codexResets, didCodex, gptResets string
	feed, tokenUsage, x              string
}

func (a announcedAnswers) client(calls *atomic.Int32) *http.Client {
	return &http.Client{Transport: resetQuotaTransport(func(r *http.Request) (*http.Response, error) {
		if calls != nil {
			calls.Add(1)
		}
		body := map[string]string{
			"codex-resets.com": a.codexResets, "didcodexreset.com": a.didCodex, "gpt-resets.com": a.gptResets,
			"codex-reset.com": a.feed, "tokenusage.dev": a.tokenUsage, "publish.x.com": a.x,
		}[r.URL.Host]
		status := http.StatusOK
		if body == "" {
			status = http.StatusServiceUnavailable
		}
		return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
}

func codexResetsAnswer(kind, at string) string {
	return `{"data":{"scheduled_reset":{"id":"` + announcedPost + `","status":"scheduled","reset_type":"` + kind + `","scheduled_for":` + at + `}}}`
}

func gptResetsAnswer(kind, at string) string {
	return `{"data":{"scheduled_reset":{"tweet_id":"` + announcedPost + `","status":"pending","reset_type":"` + kind + `","scheduled_for":` + at + `}}}`
}

func didCodexAnswer(kind, precision, timing, plans, start, end string) string {
	return `{"ok":true,"data":{"nextScheduled":{"resetType":"` + kind + `","effectiveAt":"` + start + `","schedulePrecision":"` + precision + `","scheduleTimingSource":"` + timing + `","scheduleWindow":{"startAt":"` + start + `","endAt":"` + end + `"},"scope":{"plans":[` + plans + `]},"source":{"postId":"` + announcedPost + `"}}}}`
}

const (
	announcedNone     = `{"data":{"scheduled_reset":null}}`
	announcedDidNone  = `{"ok":true,"data":{"nextScheduled":null}}`
	announcedX        = `{"author_url":"https://x.com/thsottiaux"}`
	announcedMidnight = "2026-12-20T00:00:00.000Z"
	announcedLater    = "2026-12-20T01:00:00.000Z"
	announcedMorning  = "2026-12-20T09:00:00.000Z"
)

func TestAnnouncedResetConsensus(t *testing.T) {
	quoted := func(at string) string { return `"` + at + `"` }
	exact := func(at string) string { return didCodexAnswer("global", "datetime", "explicit", `"all"`, at, at) }
	day := didCodexAnswer("global", "date", "explicit", `"all"`, "2026-12-19T08:00:00.000Z", "2026-12-20T08:00:00.000Z")
	for name, test := range map[string]struct {
		answers announcedAnswers
		status  string
		at      string
		sources int
	}{
		"three agree":                     {announcedAnswers{codexResets: codexResetsAnswer("regular", quoted(announcedMidnight)), didCodex: exact(announcedMidnight), gptResets: gptResetsAnswer("full", quoted(announcedLater)), x: announcedX}, "time", announcedMidnight, 4},
		"two agree and one is down":       {announcedAnswers{codexResets: codexResetsAnswer("regular", quoted(announcedMidnight)), didCodex: exact(announcedMidnight), x: announcedX}, "time", announcedMidnight, 3},
		"two agree against one":           {announcedAnswers{codexResets: codexResetsAnswer("regular", quoted(announcedMidnight)), didCodex: exact(announcedMidnight), gptResets: gptResetsAnswer("full", quoted(announcedMorning)), x: announcedX}, "time", announcedMidnight, 3},
		"confirmed by the feed":           {announcedAnswers{codexResets: codexResetsAnswer("regular", quoted(announcedMidnight)), didCodex: exact(announcedMidnight), feed: `{"profile":{"handle":"thsottiaux"},"tweets":[{"id":"` + announcedPost + `"}]}`}, "time", announcedMidnight, 3},
		"confirmed by tokenusage":         {announcedAnswers{codexResets: codexResetsAnswer("regular", quoted(announcedMidnight)), didCodex: exact(announcedMidnight), tokenUsage: `{"resets":[{"postId":"` + announcedPost + `"}]}`}, "time", announcedMidnight, 3},
		"agreed but unconfirmed":          {announcedAnswers{codexResets: codexResetsAnswer("regular", quoted(announcedMidnight)), didCodex: exact(announcedMidnight), tokenUsage: `{"resets":[]}`}, "reported", announcedMidnight, 2},
		"someone else's post":             {announcedAnswers{codexResets: codexResetsAnswer("regular", quoted(announcedMidnight)), didCodex: exact(announcedMidnight), x: `{"author_url":"https://x.com/other"}`}, "reported", announcedMidnight, 2},
		"only one tracker":                {announcedAnswers{codexResets: announcedNone, didCodex: exact(announcedMidnight), gptResets: announcedNone, x: announcedX}, "reported", announcedMidnight, 2},
		"times disagree":                  {announcedAnswers{codexResets: codexResetsAnswer("regular", quoted(announcedMidnight)), didCodex: exact(announcedMorning), x: announcedX}, "reported", announcedMorning, 3},
		"day only":                        {announcedAnswers{codexResets: codexResetsAnswer("regular", "null"), didCodex: day, x: announcedX}, "day", "2026-12-20T08:00:00.000Z", 3},
		"day conflicts with a time":       {announcedAnswers{codexResets: codexResetsAnswer("regular", quoted(announcedMorning)), didCodex: day, x: announcedX}, "reported", announcedMorning, 3},
		"publication date is not a day":   {announcedAnswers{codexResets: codexResetsAnswer("regular", "null"), didCodex: didCodexAnswer("global", "date", "fallback", `"all"`, "2026-12-19T08:00:00.000Z", "2026-12-20T08:00:00.000Z"), x: announcedX}, "reported", "2026-12-21T05:41:43.697Z", 3},
		"one plan only cannot set a time": {announcedAnswers{codexResets: codexResetsAnswer("regular", quoted(announcedMidnight)), didCodex: didCodexAnswer("global", "datetime", "explicit", `"pro"`, announcedMidnight, announcedMidnight), x: announcedX}, "reported", "2026-12-21T05:41:43.697Z", 3},
	} {
		t.Run(name, func(t *testing.T) {
			reset, answered := announced.Fetch(context.Background(), test.answers.client(nil), announcedNow)
			if !answered || reset == nil {
				t.Fatalf("reset %v, answered %v", reset, answered)
			}
			want, err := time.Parse(time.RFC3339Nano, test.at)
			if err != nil {
				t.Fatal(err)
			}
			if difference := time.UnixMilli(reset.At).Sub(want).Abs(); reset.Status != test.status || difference >= time.Second || len(reset.Sources) != test.sources {
				t.Fatalf("got %#v at %s, want %s at %s", reset, time.UnixMilli(reset.At).UTC(), test.status, want)
			}
			if reset.Status == "time" {
				if reset.URL != "https://x.com/thsottiaux/status/"+announcedPost || time.UnixMilli(reset.AnnouncedAt).UTC().Format(time.DateTime) != "2026-12-19 05:41:43" {
					t.Fatalf("unexpected announcement: %#v", reset)
				}
			}
		})
	}
}

func TestAnnouncedResetIgnoresBankedPastAndMissingSchedules(t *testing.T) {
	past := `"2026-12-19T11:00:00.000Z"`
	for name, answers := range map[string]announcedAnswers{
		"none":   {codexResets: announcedNone, didCodex: announcedDidNone, gptResets: announcedNone},
		"banked": {codexResets: codexResetsAnswer("banked", `"`+announcedMidnight+`"`), didCodex: didCodexAnswer("banked", "datetime", "explicit", `"all"`, announcedMidnight, announcedMidnight), gptResets: gptResetsAnswer("banked", `"`+announcedMidnight+`"`)},
		"past":   {codexResets: codexResetsAnswer("regular", past), gptResets: gptResetsAnswer("full", past)},
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			reset, answered := announced.Fetch(context.Background(), answers.client(&calls), announcedNow)
			if reset != nil || !answered {
				t.Fatalf("reset %#v, answered %v", reset, answered)
			}
			if calls.Load() != 3 {
				t.Fatalf("%d calls, want only the trackers", calls.Load())
			}
		})
	}
	if reset, answered := announced.Fetch(context.Background(), announcedAnswers{didCodex: `<html>`}.client(nil), announcedNow); reset != nil || answered {
		t.Fatalf("unreachable trackers answered: %#v", reset)
	}
}

func TestAnnouncedResetRequestsCarryNoUserData(t *testing.T) {
	answers := announcedAnswers{codexResets: codexResetsAnswer("regular", `"`+announcedMidnight+`"`), x: announcedX}
	next := answers.client(nil).Transport
	client := &http.Client{Transport: resetQuotaTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Scheme != "https" || len(r.Header) != 2 || r.Header.Get("User-Agent") != "quota-reset-monitor/1.0" {
			t.Errorf("unexpected request: %s %s %v", r.Method, r.URL, r.Header)
		}
		return next.RoundTrip(r)
	})}
	announced.Fetch(context.Background(), client, announcedNow)
}

func TestAnnouncedResetCacheLimitsPollingAndSurvivesOutages(t *testing.T) {
	var calls atomic.Int32
	online := announcedAnswers{codexResets: codexResetsAnswer("regular", `"`+announcedMidnight+`"`), didCodex: didCodexAnswer("global", "datetime", "explicit", `"all"`, announcedMidnight, announcedMidnight), gptResets: announcedNone, x: announcedX}.client(&calls)
	var offlineCalls atomic.Int32
	offline := announcedAnswers{}.client(&offlineCalls)
	waitFor := func(done func() bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("background refresh did not finish")
			}
		}
	}

	var cache announced.Cache
	if reset := cache.Current(online, announcedNow); reset != nil {
		t.Fatalf("first answer must not wait for the trackers: %#v", reset)
	}
	waitFor(func() bool { return cache.Current(online, announcedNow) != nil })
	cache.Current(online, announcedNow.Add(9*time.Minute))
	if calls.Load() != 6 {
		t.Fatalf("%d calls, want one round of 6", calls.Load())
	}
	cache.Current(offline, announcedNow.Add(10*time.Minute))
	waitFor(func() bool { return offlineCalls.Load() == 3 })
	time.Sleep(20 * time.Millisecond)
	if cache.Current(offline, announcedNow.Add(11*time.Minute)) == nil {
		t.Fatal("an outage dropped the known reset")
	}
	if reset := cache.Current(offline, announcedNow.Add(12*time.Hour)); reset != nil {
		t.Fatalf("a passed reset is still shown: %#v", reset)
	}
	encoded, err := json.Marshal(announced.Reset{Status: "time", At: 1})
	if err != nil || !strings.Contains(string(encoded), `"at":1`) {
		t.Fatalf("unexpected encoding: %s, %v", encoded, err)
	}
}
