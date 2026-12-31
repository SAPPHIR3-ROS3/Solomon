package capture

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
)

const (
	tick          = 30 * time.Second
	limitsAge     = 5 * time.Minute
	fiveHours     = 5 * time.Hour
	attempts      = 3
	shortChat     = 2
	failureDetail = 300
	untitled      = "Untitled chat"
)

type Limit struct {
	Label   string
	Percent float64
	Window  time.Duration
}

func (l Limit) covers(model string) bool {
	model = strings.ToLower(model)
	cursor := strings.HasPrefix(model, "cursor-") || strings.HasPrefix(model, "composer") || model == "auto" || model == "default"
	switch l.Label {
	case "Weekly Sonnet limit":
		return strings.Contains(model, "sonnet")
	case "Weekly Opus limit":
		return strings.Contains(model, "opus")
	case "Weekly OAuth apps limit":
		return false
	case "Cursor Models":
		return cursor
	case "Other Models":
		return !cursor
	}
	return true
}

type Queue struct {
	Config    func(secrets bool) (*config.Root, error)
	Projects  func() (map[string]string, error)
	Completed func(context.Context, *config.Root, []chatstore.Digest) ([]chatstore.Digest, error)
	Busy      func(memory.ChatKey) bool
	Limits    func(context.Context, *config.Root, *config.Provider) ([]Limit, error)
	Backend   func(context.Context, *config.Root, *config.Provider) (llm.CompletionBackend, error)
	Now       func() time.Time

	limits map[string]knownLimits
	shown  Status
}

type knownLimits struct {
	at     time.Time
	limits []Limit
	err    error
}

type job struct {
	key      memory.ChatKey
	project  string
	title    string
	provider string
	model    string
	activity time.Time
	progress memory.Progress
}

var wake = make(chan struct{}, 1)

func Wake() {
	select {
	case wake <- struct{}{}:
	default:
	}
}

func (q *Queue) Run(ctx context.Context) {
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	problem := ""
	for {
		again, err := q.Step(ctx)
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			problem = ""
		} else if err.Error() != problem {
			problem = err.Error()
			warn("memory queue step failed", err)
		}
		if again && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-wake:
		}
	}
}

func (q *Queue) Step(ctx context.Context) (again bool, err error) {
	cfg, err := q.Config(false)
	if err != nil || cfg == nil {
		return false, err
	}
	settings := cfg.MemoryCapture()
	urgent, err := memory.Urgent(ctx)
	if err != nil {
		return false, err
	}
	jobs, status, last, err := q.jobs(ctx, cfg)
	if err != nil {
		return false, err
	}
	review, reviewed, err := memory.NextReview(ctx, reviewFrom, reviewUpTo)
	if err != nil {
		return false, err
	}
	if reviewed.After(last) {
		last = reviewed
	}
	status.Enabled, status.ChatsPerHour, status.Urgent = settings.Enabled, settings.ChatsPerHour, urgent
	status.FiveHourLimit, status.WeeklyLimit = settings.FiveHourLimit, settings.WeeklyLimit
	pause := time.Hour / time.Duration(settings.ChatsPerHour)
	switch next := last.Add(pause); {
	case len(jobs) == 0 && (review == nil || urgent > 0):
		if urgent > 0 {
			err = memory.SetUrgent(ctx, 0)
			status.Urgent = 0
		}
		return false, errors.Join(err, q.show(ctx, status))
	case urgent > 0:
	case !settings.Enabled:
		status.Waiting = "paused in the settings"
		return false, q.show(ctx, status)
	case q.Now().Before(next):
		status.Waiting, status.NextAt = "pace", next.UTC().Truncate(time.Second)
		return false, q.show(ctx, status)
	}
	if cfg, err = q.Config(true); err != nil || cfg == nil {
		return false, err
	}
	if review != nil && urgent == 0 {
		if choice := cfg.Memory.Model; choice != "" && choice != "chat" {
			provider, model, _ := strings.Cut(choice, "/")
			own := *cfg
			if err := config.AssignCurrentModel(&own, provider, model); err != nil {
				return false, err
			}
			cfg = &own
		}
		status.Waiting = q.overLimit(ctx, cfg, settings, cfg.Current.Provider, cfg.Current.Model)
		if status.Waiting == "" {
			status.Reading = "tidying the memories"
			return true, errors.Join(q.show(ctx, status), q.tidy(ctx, cfg, review))
		}
	}
	next, waiting := q.choose(ctx, cfg, settings, jobs, urgent > 0)
	if next == nil {
		status.Waiting = cmp.Or(waiting, status.Waiting)
		return false, q.show(ctx, status)
	}
	status.Waiting = ""
	status.Reading = next.project + ": " + next.title
	if err := q.show(ctx, status); err != nil {
		return false, err
	}
	asked, err := q.read(ctx, cfg, *next)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err != nil {
		return false, err
	}
	if asked && urgent > 0 {
		if err := memory.TakeUrgent(ctx); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (q *Queue) jobs(ctx context.Context, cfg *config.Root) (jobs []job, status Status, last time.Time, err error) {
	progress, err := memory.ReadProgress(ctx)
	if err != nil {
		return nil, status, last, err
	}
	names, err := q.Projects()
	if err != nil {
		return nil, status, last, err
	}
	all, err := chatstore.ListDigests(ctx)
	if err != nil {
		return nil, status, last, err
	}
	all = slices.DeleteFunc(all, func(chat chatstore.Digest) bool { return names[chat.Project] == "" })
	completed, err := q.Completed(ctx, cfg, all)
	if err != nil {
		return nil, status, last, err
	}
	for _, state := range progress {
		status.Saved += state.Saved
		if state.TriedAt.After(last) {
			last = state.TriedAt
		}
	}
	status.InUse = len(all) - len(completed)
	var problem time.Time
	for _, chat := range completed {
		next := job{
			key: memory.ChatKey{Project: chat.Project, Chat: chat.Session.ID}, project: names[chat.Project], title: cmp.Or(chat.Session.Title, untitled),
			provider: cmp.Or(chat.Session.ModelProvider, cfg.Current.Provider), model: cmp.Or(chat.Session.ModelID, cfg.Current.Model),
			activity: chatstore.SessionActivityTime(chat.Session),
		}
		if choice := cfg.Memory.Model; choice != "" && choice != "chat" {
			next.provider, next.model, _ = strings.Cut(choice, "/")
		}
		next.progress = progress[next.key]
		failed := next.progress.Failures >= attempts && !next.activity.After(next.progress.TriedAt)
		switch {
		case chat.Questions <= shortChat:
			status.Skipped++
		case !next.activity.After(next.progress.ReadUntil):
			status.Read++
		case config.ProviderByName(cfg, next.provider) == nil:
			status.Failed++
			if status.Problem == "" {
				status.Problem = fmt.Sprintf("provider %q is not connected", next.provider)
			}
		case failed:
			status.Failed++
		default:
			status.Remaining++
			jobs = append(jobs, next)
		}
		if next.progress.Failures > 0 && next.progress.TriedAt.After(problem) {
			problem, status.Problem = next.progress.TriedAt, next.title+": "+next.progress.Detail
		}
	}
	slices.SortFunc(jobs, func(a, b job) int {
		return cmp.Or(cmp.Compare(a.progress.Failures, b.progress.Failures), b.activity.Compare(a.activity), cmp.Compare(a.key.Chat, b.key.Chat))
	})
	return jobs, status, last, nil
}

func (q *Queue) choose(ctx context.Context, cfg *config.Root, settings config.MemoryCapture, jobs []job, urgent bool) (*job, string) {
	waiting := ""
	for index := range jobs {
		reason := ""
		if q.Busy(jobs[index].key) {
			reason = "the chat is running"
		} else if !urgent {
			reason = q.overLimit(ctx, cfg, settings, jobs[index].provider, jobs[index].model)
		}
		if reason == "" {
			return &jobs[index], ""
		}
		waiting = cmp.Or(waiting, reason)
	}
	return nil, waiting
}

func (q *Queue) overLimit(ctx context.Context, cfg *config.Root, settings config.MemoryCapture, provider, model string) string {
	known, ok := q.limits[provider]
	if !ok || q.Now().Sub(known.at) >= limitsAge {
		known = knownLimits{at: q.Now()}
		known.limits, known.err = q.Limits(ctx, cfg, config.ProviderByName(cfg, provider))
		if q.limits == nil {
			q.limits = map[string]knownLimits{}
		}
		q.limits[provider] = known
	}
	if known.err != nil {
		return fmt.Sprintf("the quota of %s cannot be read: %v", provider, known.err)
	}
	for _, limit := range known.limits {
		if !limit.covers(model) {
			continue
		}
		allowed := settings.WeeklyLimit
		if limit.Window <= fiveHours {
			allowed = settings.FiveHourLimit
		}
		if limit.Percent >= float64(allowed) {
			return fmt.Sprintf("%s, %s: %.0f%% used, the limit for memories is %d%%", provider, limit.Label, limit.Percent, allowed)
		}
	}
	return ""
}

func (q *Queue) read(ctx context.Context, cfg *config.Root, next job) (asked bool, err error) {
	session, err := chatstore.ReadSession(next.key.Project, next.key.Chat)
	state := next.progress
	if err == nil {
		lines := unread(session, state.ReadUntil)
		part, more := firstPart(lines)
		if slices.ContainsFunc(part, func(line line) bool { return line.user }) {
			asked = true
			var saved int
			saved, err = q.extract(ctx, cfg, next, part)
			state.TriedAt = q.Now()
			state.Saved += saved
		}
		if err == nil {
			state.ReadUntil, state.Failures, state.Detail = chatstore.SessionActivityTime(session), 0, ""
			if more {
				state.ReadUntil = part[len(part)-1].at
			}
		}
	}
	if ctx.Err() != nil {
		return asked, ctx.Err()
	}
	if err != nil {
		if next.activity.After(next.progress.TriedAt) {
			state.Failures = 0
		}
		detail := []rune(err.Error())
		state.TriedAt = q.Now()
		state.Failures++
		state.Detail = string(detail[:min(len(detail), failureDetail)])
		warn("reading memories from a chat failed", err)
	}
	if asked {
		if _, err := chatstore.ReadSession(next.key.Project, next.key.Chat); errors.Is(err, os.ErrNotExist) {
			return asked, memory.ForgetChats(ctx, next.key.Project, []string{next.key.Chat})
		}
	}
	return asked, memory.SaveProgress(ctx, next.key, state)
}

func (q *Queue) extract(ctx context.Context, cfg *config.Root, next job, lines []line) (int, error) {
	own := *cfg
	if err := config.AssignCurrentModel(&own, next.provider, next.model); err != nil {
		return 0, err
	}
	backend, err := q.Backend(ctx, &own, config.ProviderByName(&own, next.provider))
	if err != nil {
		return 0, err
	}
	reading, err := newReading(ctx, memory.Origin{Project: next.key.Project, Chat: next.key.Chat}, next.project, lines)
	if err != nil {
		return 0, err
	}
	return reading.ask(ctx, backend, &own, next.model)
}
