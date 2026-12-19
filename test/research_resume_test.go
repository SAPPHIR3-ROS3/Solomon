package test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/transport"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
)

type resumeResearchBackend struct {
	surfaceResearchBackend
	failExtraction bool
	failReport     bool
}

func (b *resumeResearchBackend) CompleteText(ctx context.Context, req llm.SimpleCompletionRequest) (string, error) {
	if b.failExtraction && strings.Contains(req.User, "extracting research evidence") {
		return "", errors.New("offline model")
	}
	if b.failReport && strings.Contains(req.User, "Write a **long") {
		return "", errors.New("weekly limit reached")
	}
	return limitsCompletion(ctx, req.User)
}

func (b *resumeResearchBackend) StreamText(ctx context.Context, req llm.SimpleCompletionRequest, _ io.Writer, _ llm.StreamOpts) (string, llm.UsageStats, error) {
	text, err := b.CompleteText(ctx, req)
	return text, llm.UsageStats{}, err
}

func TestResearchResumeRestoresFailedAndPendingURLs(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	manager := research.GlobalManager()
	var firstAttempts []string
	completed := make(chan research.JobRecord, 2)
	req := research.StartRequest{
		ProjectHex: testProjectHex,
		Question:   "research resume test",
		Category:   "general",
		Cfg:        &config.Root{WebSearchEngine: search.InternalEngineName, ResearchMaxRounds: 1, ResearchMaxURLsPerRound: 3},
		Backend:    &resumeResearchBackend{failExtraction: true},
		Search:     limitsSearch{},
		Fetch: limitsFetch(func(_ context.Context, req webfetch.Request) (webfetch.Result, error) {
			page := strings.TrimPrefix(req.URL, "https://example.test/")
			firstAttempts = append(firstAttempts, page)
			if page == "one" {
				return webfetch.Result{}, transport.NewProviderHTTPError(http.StatusServiceUnavailable, "", time.Millisecond)
			}
			return webfetch.Result{Markdown: "Evidence"}, nil
		}),
		OnDone: func(rec research.JobRecord) { completed <- rec },
	}
	job, err := manager.Start(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Delete(testProjectHex, job.ID)
	paused := waitResearchResult(t, completed)
	if paused.Status != research.StatusPaused || !slices.Equal(firstAttempts, []string{"one", "one", "two"}) {
		t.Fatalf("status = %s, attempts = %v", paused.Status, firstAttempts)
	}
	var saved research.JobRecord
	if err := chatstore.ReadResearchJobFile(testProjectHex, paused.Slug, &saved); err != nil || len(saved.PendingURLs) != 3 {
		t.Fatalf("persisted queue = %+v, error = %v", saved.PendingURLs, err)
	}

	var resumedAttempts []string
	req.Backend = &resumeResearchBackend{}
	req.Fetch = limitsFetch(func(_ context.Context, req webfetch.Request) (webfetch.Result, error) {
		resumedAttempts = append(resumedAttempts, strings.TrimPrefix(req.URL, "https://example.test/"))
		return webfetch.Result{Markdown: "Evidence"}, nil
	})
	resumeResearchForTest(t, manager, job.ID, req)
	done := waitResearchResult(t, completed)
	if done.Status != research.StatusDone || len(done.Findings) != 3 || !slices.Equal(resumedAttempts, []string{"one", "two", "three"}) {
		t.Fatalf("status = %s, findings = %d, attempts = %v, error = %s", done.Status, len(done.Findings), resumedAttempts, done.Error)
	}
}

func TestResearchResumeRestoresLegacyCheckpoint(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	manager := research.GlobalManager()
	successful, failed, waiting := "https://example.test/successful", "https://example.test/failed", "https://example.test/waiting"
	paused := research.JobRecord{
		ID: "legacy-resume", Slug: "legacy-resume", ProjectHex: testProjectHex,
		Question: "research resume test", Category: "general", Status: research.StatusPaused, Round: 1,
		Findings:    []research.Finding{{URL: successful, Summary: "Previously read."}},
		URLsFetched: []string{successful, failed, waiting},
		URLAttempts: []research.URLAttempt{{URL: successful, Status: research.URLAttemptOK}, {URL: failed, Status: research.URLAttemptFetchFailed}},
	}
	if err := chatstore.WriteResearchJobFile(testProjectHex, paused.Slug, paused); err != nil {
		t.Fatal(err)
	}
	defer manager.Delete(testProjectHex, paused.ID)
	var attempts []string
	completed := make(chan research.JobRecord, 1)
	req := research.StartRequest{
		Cfg:     &config.Root{WebSearchEngine: search.InternalEngineName, ResearchMaxRounds: 1, ResearchMaxURLsPerRound: 3},
		Backend: &resumeResearchBackend{},
		Fetch: limitsFetch(func(_ context.Context, req webfetch.Request) (webfetch.Result, error) {
			attempts = append(attempts, req.URL)
			return webfetch.Result{Markdown: "Evidence"}, nil
		}),
		OnDone: func(rec research.JobRecord) { completed <- rec },
	}
	resumeResearchForTest(t, manager, paused.ID, req)
	done := waitResearchResult(t, completed)
	if done.Status != research.StatusDone || len(done.Findings) != 3 || done.Stats.SearchFailures != 0 || !slices.Equal(attempts, []string{failed, waiting}) {
		t.Fatalf("status = %s, findings = %d, attempts = %v, error = %s", done.Status, len(done.Findings), attempts, done.Error)
	}
}

func TestResearchPausesRoundWhenLLMIsUnavailable(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	manager := research.GlobalManager()
	var firstAttempts []string
	completed := make(chan research.JobRecord, 2)
	req := research.StartRequest{
		ProjectHex: testProjectHex,
		Question:   "research llm outage test",
		Category:   "general",
		Cfg:        &config.Root{WebSearchEngine: search.InternalEngineName, ResearchMaxRounds: 3, ResearchMaxURLsPerRound: 3},
		Backend:    &resumeResearchBackend{failExtraction: true},
		Search:     limitsSearch{},
		Fetch: limitsFetch(func(_ context.Context, req webfetch.Request) (webfetch.Result, error) {
			firstAttempts = append(firstAttempts, strings.TrimPrefix(req.URL, "https://example.test/"))
			return webfetch.Result{Markdown: "Evidence"}, nil
		}),
		OnDone: func(rec research.JobRecord) { completed <- rec },
	}
	job, err := manager.Start(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Delete(testProjectHex, job.ID)
	paused := waitResearchResult(t, completed)
	if paused.Status != research.StatusPaused || paused.Round != 1 || len(paused.PendingURLs) != 3 || paused.Stats.URLLLMFailed != 1 || !slices.Equal(firstAttempts, []string{"one"}) {
		t.Fatalf("status = %s, round = %d, pending = %d, llm failed = %d, attempts = %v", paused.Status, paused.Round, len(paused.PendingURLs), paused.Stats.URLLLMFailed, firstAttempts)
	}

	req.Backend = &resumeResearchBackend{}
	req.Fetch = limitsFetch(func(context.Context, webfetch.Request) (webfetch.Result, error) {
		return webfetch.Result{Markdown: "Evidence"}, nil
	})
	resumeResearchForTest(t, manager, job.ID, req)
	done := waitResearchResult(t, completed)
	if done.Status != research.StatusDone || done.Stats.Rounds != 3 || done.Stats.URLReadOK != len(done.Findings) || done.Stats.URLLLMFailed != 0 || done.Stats.URLFetchFailed != 0 {
		t.Fatalf("status = %s, stats = %+v, error = %s", done.Status, done.Stats, done.Error)
	}
}

func TestResearchPausesWhenReportWritingFails(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	manager := research.GlobalManager()
	completed := make(chan research.JobRecord, 2)
	fetches := 0
	req := research.StartRequest{
		ProjectHex: testProjectHex,
		Question:   "research report outage test",
		Category:   "general",
		Cfg:        &config.Root{WebSearchEngine: search.InternalEngineName, ResearchMaxRounds: 1, ResearchMaxURLsPerRound: 1},
		Backend:    &resumeResearchBackend{failReport: true},
		Search:     limitsSearch{},
		Fetch: limitsFetch(func(context.Context, webfetch.Request) (webfetch.Result, error) {
			fetches++
			return webfetch.Result{Markdown: "Evidence"}, nil
		}),
		OnDone: func(rec research.JobRecord) { completed <- rec },
	}
	job, err := manager.Start(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Delete(testProjectHex, job.ID)
	paused := waitResearchResult(t, completed)
	if paused.Status != research.StatusPaused || paused.Phase != research.PhaseWriting || len(paused.Findings) != 2 || !strings.Contains(paused.Error, "weekly limit") {
		t.Fatalf("status = %s, phase = %s, findings = %d, error = %s", paused.Status, paused.Phase, len(paused.Findings), paused.Error)
	}

	fetchesBefore := fetches
	req.Backend = &resumeResearchBackend{}
	resumeResearchForTest(t, manager, job.ID, req)
	done := waitResearchResult(t, completed)
	if done.Status != research.StatusDone || fetches != fetchesBefore || len(done.Findings) != 2 {
		t.Fatalf("status = %s, fetches = %d -> %d, findings = %d, error = %s", done.Status, fetchesBefore, fetches, len(done.Findings), done.Error)
	}
}

func TestResearchURLStatsCountLatestOutcome(t *testing.T) {
	var rec research.JobRecord
	research.ApplyURLAttemptForTest(&rec, research.ProgressEvent{URL: "https://example.test/a", Message: research.URLAttemptLLMFailed})
	research.ApplyURLAttemptForTest(&rec, research.ProgressEvent{URL: "https://example.test/a", Message: research.URLAttemptOK, Previous: research.URLAttemptLLMFailed})
	if rec.Stats.URLReadOK != 1 || rec.Stats.URLLLMFailed != 0 || len(rec.URLAttempts) != 2 {
		t.Fatalf("stats = %+v, attempts = %d", rec.Stats, len(rec.URLAttempts))
	}
}

func waitResearchResult(t *testing.T, completed <-chan research.JobRecord) research.JobRecord {
	t.Helper()
	select {
	case rec := <-completed:
		return rec
	case <-time.After(5 * time.Second):
		t.Fatal("research did not finish")
		return research.JobRecord{}
	}
}

func resumeResearchForTest(t *testing.T, manager *research.Manager, id string, req research.StartRequest) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for {
		_, err := manager.Resume(context.Background(), testProjectHex, id, req)
		if err == nil {
			return
		}
		if !strings.Contains(err.Error(), "already running") || time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond)
	}
}
