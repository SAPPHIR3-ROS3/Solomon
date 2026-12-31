package test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/capture"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/quota"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooloutput"
)

type queueRig struct {
	*capture.Queue
	t        *testing.T
	now      time.Time
	cfg      *config.Root
	backend  *readerBackend
	limits   map[string][]capture.Limit
	limitErr error
	busy     string
	inUse    string
}

func newQueueRig(t *testing.T) *queueRig {
	t.Helper()
	setSolomonHome(t, t.TempDir())
	rig := &queueRig{t: t, now: captureNow, backend: &readerBackend{}, limits: map[string][]capture.Limit{}}
	rig.cfg = &config.Root{Current: config.Current{Provider: "p", Model: "m"}, Providers: map[string]*config.Provider{}}
	for _, name := range []string{"p", "q"} {
		rig.cfg.Providers[name] = &config.Provider{Name: name, BaseURL: "http://127.0.0.1:9", APIKey: "k", AuthKind: config.AuthKindAPIKey}
	}
	rig.cfg.Memory.Capture = new(true)
	rig.restart()
	return rig
}

func (r *queueRig) restart() {
	r.Queue = &capture.Queue{
		Config:   func(bool) (*config.Root, error) { return r.cfg, nil },
		Projects: func() (map[string]string, error) { return map[string]string{"a": "alpha"}, nil },
		Completed: func(_ context.Context, _ *config.Root, chats []chatstore.Digest) ([]chatstore.Digest, error) {
			return slices.DeleteFunc(slices.Clone(chats), func(chat chatstore.Digest) bool { return chat.Session.ID == r.inUse }), nil
		},
		Busy: func(chat memory.ChatKey) bool { return chat.Chat == r.busy },
		Limits: func(_ context.Context, _ *config.Root, provider *config.Provider) ([]capture.Limit, error) {
			return r.limits[provider.Name], r.limitErr
		},
		Backend: func(context.Context, *config.Root, *config.Provider) (llm.CompletionBackend, error) {
			return r.backend, nil
		},
		Now: func() time.Time { return r.now },
	}
}

func (r *queueRig) chat(project string, session *chatstore.Session) {
	r.t.Helper()
	if err := chatstore.WriteSession(project, session); err != nil {
		r.t.Fatal(err)
	}
}

func (r *queueRig) work() string {
	r.t.Helper()
	before := len(r.backend.asked)
	for range 20 {
		again, err := r.Step(r.t.Context())
		if err != nil {
			r.t.Fatal(err)
		}
		if !again {
			var read []string
			for _, request := range r.backend.asked[before:] {
				_, first, _ := strings.Cut(request.User, "<conversation>\nUser, ")
				_, first, _ = strings.Cut(first, ":\n")
				first, _, _ = strings.Cut(first, " ")
				read = append(read, first)
			}
			return strings.Join(read, " ")
		}
	}
	r.t.Fatal("the queue never stops")
	return ""
}

func (r *queueRig) status() capture.Status {
	r.t.Helper()
	status, err := capture.ReadStatus(r.t.Context())
	if err != nil || status == nil {
		r.t.Fatalf("status = %v, %v", status, err)
	}
	return *status
}

func (r *queueRig) expect(step, want string) {
	r.t.Helper()
	if got := r.work(); got != want {
		r.t.Fatalf("%s: read %q, want %q (%+v)", step, got, want, r.status())
	}
}

func questions(name string) []string { return []string{name + " one", name + " two", name + " three"} }

func TestMemoryReadingOptIn(t *testing.T) {
	rig := newQueueRig(t)
	rig.cfg.Memory.Capture = nil
	rig.chat("a", talk("example", captureNow, questions("example")...))
	rig.expect("default", "")
	rig.cfg.Memory.Model = "q/custom/model"
	rig.cfg.Memory.Capture = new(true)
	rig.expect("enabled", "example")
	if got := rig.backend.asked[0].Model; got != "custom/model" {
		t.Fatal(got)
	}
}

func TestMemoryQueueGoesBackwardsAtItsPace(t *testing.T) {
	rig := newQueueRig(t)
	rig.expect("without chats", "")
	for index, name := range []string{"oldest", "newest", "middle"} {
		rig.chat("a", talk(name, captureNow.AddDate(0, 0, []int{-9, -1, -5}[index]), questions(name)...))
	}
	rig.chat("a", talk("short", captureNow, "short one", "short two"))
	rig.chat("removed", talk("orphan", captureNow, questions("orphan")...))
	rig.chat("a", talk("open", captureNow, questions("open")...))
	rig.inUse = "open"
	rig.expect("first", "newest")
	status := rig.status()
	if status.Read != 1 || status.Remaining != 2 || status.Skipped != 1 || status.InUse != 1 || status.Waiting != "pace" || !status.NextAt.Equal(captureNow.Add(30*time.Minute)) || status.HoursLeft != 1 || status.Reading != "" {
		t.Fatalf("status = %+v", status)
	}
	rig.now = captureNow.Add(29 * time.Minute)
	rig.restart()
	rig.expect("restarted too early", "")
	rig.now = captureNow.Add(30 * time.Minute)
	rig.expect("second", "middle")
	pace := 60
	rig.cfg.Memory.ChatsPerHour = &pace
	rig.now = rig.now.Add(time.Minute)
	rig.expect("faster", "oldest")
	rig.now = rig.now.Add(time.Hour)
	rig.inUse = ""
	rig.expect("closed later", "open")
	rig.now = rig.now.Add(time.Hour)
	rig.expect("all read", "")
	rig.chat("a", talk("newest", rig.now, append(questions("newest"), "again four")...))
	rig.expect("new messages", "newest")
	if status := rig.status(); status.Read != 4 || status.Remaining != 0 || status.Waiting != "" || status.HoursLeft != 0 {
		t.Fatalf("final status = %+v", status)
	}
}

func TestMemoryQueueReadsOnlyNewMessages(t *testing.T) {
	rig := newQueueRig(t)
	session := talk("chat", captureNow.Add(-time.Hour), questions("first")...)
	rig.chat("a", session)
	rig.expect("whole chat", "first")
	later := talk("chat", captureNow, "second question")
	session.Messages = append(session.Messages, later.Messages...)
	session.LastMessageAt, session.LastUserMessageAt = later.LastMessageAt, later.LastUserMessageAt
	chatstore.ApplyCompaction(session, commands.CompactSummaryBody("---", "summary", ""), captureNow)
	rig.chat("a", session)
	rig.now = captureNow.Add(time.Hour)
	rig.expect("the rest, from the archive", "second")
	if last := rig.backend.asked[1].User; strings.Contains(last, "first one") || strings.Contains(last, "Conversation summary") {
		t.Fatalf("read again: %s", last)
	}
	rig.now = rig.now.Add(time.Hour)
	rig.expect("nothing new", "")
}

func TestMemoryQueueSplitsLongChats(t *testing.T) {
	rig := newQueueRig(t)
	var long []string
	for index := range 20 {
		long = append(long, fmt.Sprintf("part%02d %s", index, strings.Repeat("x", 9000)))
	}
	rig.chat("a", talk("long", captureNow, long...))
	if err := memory.SetUrgent(t.Context(), 9); err != nil {
		t.Fatal(err)
	}
	rig.work()
	joined := ""
	for _, request := range rig.backend.asked {
		joined += request.User
		if len(request.User) > 90000 {
			t.Errorf("one part has %d bytes", len(request.User))
		}
	}
	if len(rig.backend.asked) != 3 || rig.status().Read != 1 || rig.status().Urgent != 0 {
		t.Fatalf("%d parts, %+v", len(rig.backend.asked), rig.status())
	}
	for index := range 20 {
		if strings.Count(joined, fmt.Sprintf("\npart%02d ", index)) != 1 {
			t.Errorf("part %d was not read once", index)
		}
	}
}

func TestMemoryQueueRespectsLimitsAndPause(t *testing.T) {
	rig := newQueueRig(t)
	for index, provider := range []string{"p", "p", "q"} {
		name := fmt.Sprintf("%s%d", provider, index)
		session := talk(name, captureNow.AddDate(0, 0, -index), questions(name)...)
		session.ModelProvider, session.ModelID = provider, "claude-sonnet"
		rig.chat("a", session)
	}
	rig.limits["p"] = []capture.Limit{{Label: "Weekly Opus limit", Percent: 100, Window: 7 * 24 * time.Hour}, {Label: "5 hours", Percent: 60, Window: 5 * time.Hour}}
	rig.expect("the first provider is over its limit", "q2")
	rig.now = rig.now.Add(time.Hour)
	rig.expect("over the limit", "")
	if waiting := rig.status().Waiting; !strings.Contains(waiting, "5 hours: 60% used") {
		t.Fatalf("waiting = %q", waiting)
	}
	rig.limits["p"] = []capture.Limit{{Label: "Weekly limit", Percent: 79, Window: 7 * 24 * time.Hour}}
	rig.expect("the quota is remembered", "")
	rig.limitErr = errors.New("offline")
	rig.now = rig.now.Add(5 * time.Minute)
	rig.expect("unknown quota", "")
	if waiting := rig.status().Waiting; !strings.Contains(waiting, "offline") {
		t.Fatalf("waiting = %q", waiting)
	}
	rig.limitErr = nil
	rig.now = rig.now.Add(5 * time.Minute)
	rig.busy = "p0"
	rig.expect("a running chat", "p1")
	rig.now = rig.now.Add(time.Hour)
	rig.expect("only the running chat", "")
	if waiting := rig.status().Waiting; waiting != "the chat is running" {
		t.Fatalf("waiting = %q", waiting)
	}
	off := false
	rig.busy, rig.cfg.Memory.Capture = "", &off
	rig.expect("paused", "")
	if status := rig.status(); status.Enabled || status.Waiting != "paused in the settings" {
		t.Fatalf("status = %+v", status)
	}
	if limits, err := quota.Limits(t.Context(), rig.cfg, rig.cfg.Providers["p"]); err != nil || limits != nil {
		t.Fatalf("limits of a provider without quota = %v, %v", limits, err)
	}
}

func TestMemoryQueueReadsImmediatelyOnRequest(t *testing.T) {
	rig := newQueueRig(t)
	for index := range 4 {
		name := fmt.Sprintf("chat%d", index)
		rig.chat("a", talk(name, captureNow.AddDate(0, 0, -index), questions(name)...))
	}
	off := false
	rig.cfg.Memory.Capture = &off
	rig.limits["p"] = []capture.Limit{{Label: "5 hours", Percent: 100, Window: 5 * time.Hour}}
	if err := memory.SetUrgent(t.Context(), 2); err != nil {
		t.Fatal(err)
	}
	rig.expect("two now", "chat0 chat1")
	if status := rig.status(); status.Urgent != 0 || status.Remaining != 2 || status.Waiting != "paused in the settings" {
		t.Fatalf("status = %+v", status)
	}
}

func TestMemoryQueueRetriesThenGivesUp(t *testing.T) {
	rig := newQueueRig(t)
	rig.chat("a", talk("bad", captureNow, questions("bad")...))
	rig.chat("a", talk("good", captureNow.Add(-time.Hour), questions("good")...))
	lost := talk("lost", captureNow, questions("lost")...)
	lost.ModelProvider = "gone"
	rig.chat("a", lost)
	rig.backend.answer = func(request llm.SimpleCompletionRequest) (string, error) {
		if strings.Contains(request.User, "bad one") {
			return "I cannot do that", nil
		}
		return noMemories, nil
	}
	var read []string
	for range 6 {
		read = append(read, rig.work())
		rig.now = rig.now.Add(time.Hour)
	}
	if got := strings.Join(read, ","); got != "bad,good,bad,bad,," {
		t.Fatalf("read = %q", got)
	}
	if status := rig.status(); status.Failed != 2 || status.Read != 1 || status.Remaining != 0 || !strings.Contains(status.Problem, "did not return the memories") {
		t.Fatalf("status = %+v", status)
	}
	rig.chat("a", talk("bad", rig.now, append(questions("bad"), "more")...))
	rig.expect("new activity", "bad")
	if progress := readUntil(t, "a", "bad"); progress.Failures != 1 || !progress.ReadUntil.IsZero() {
		t.Fatalf("progress = %+v", progress)
	}
}

func TestMemoryQueueForgetsAChatDeletedWhileReading(t *testing.T) {
	rig := newQueueRig(t)
	rig.chat("a", talk("chat", captureNow, questions("chat")...))
	rig.backend.answer = func(llm.SimpleCompletionRequest) (string, error) {
		ids, err := chatstore.DeleteChat("a", "chat")
		return "{\"memories\":[{\"kind\":\"fact\",\"text\":\"Gone\",\"wing\":\"w\",\"room\":\"r\"}]}", errors.Join(err, tooloutput.RemoveDeletedChat("a", ids))
	}
	rig.expect("deleted", "chat")
	if got := texts(recall(t, memory.Scope{AllProjects: true}, memory.Query{})); got != "" {
		t.Fatalf("memories = %q", got)
	}
	if progress := readUntil(t, "a", "chat"); !progress.TriedAt.IsZero() {
		t.Fatalf("progress = %+v", progress)
	}
}

func TestMemoryQueueChecksWhatTheModelProposes(t *testing.T) {
	rig := newQueueRig(t)
	known, err := memory.Remember(t.Context(), memory.Origin{Project: "a", Chat: "old", At: captureNow.AddDate(0, 0, -3)}, memory.Entry{Kind: "fact", Text: "Il server usa la porta 8080", Keywords: "server porta", Wing: "w", Room: "server"})
	if err != nil {
		t.Fatal(err)
	}
	rig.chat("a", talk("chat", captureNow, "Il server ora usa la porta 9090", "Mi piacciono le risposte brevi", "Mai aggiungere sleep"))
	rig.backend.answer = func(request llm.SimpleCompletionRequest) (string, error) {
		if !strings.Contains(request.User, known.ID+" (fact, 2026-12-27, w / server): Il server usa la porta 8080") || !strings.Contains(request.User, "Project of the conversation: alpha") {
			t.Errorf("request = %s", request.User)
		}
		return "Here they are:\n{\"memories\":[" + strings.Join([]string{
			"{\"id\":\"" + known.ID + "\",\"kind\":\"fact\",\"text\":\"Il server usa la porta 9090\",\"quote\":\"ora usa la porta 9090\",\"wing\":\"w\",\"room\":\"server\"}",
			"{\"kind\":\"preference\",\"text\":\"Risposte brevi\",\"quote\":\"mi piacciono le risposte brevi\",\"wing\":\"persona\",\"room\":\"stile\",\"everywhere\":true}",
			"{\"kind\":\"rule\",\"text\":\"Mai sleep\",\"quote\":\"Mai aggiungere sleep\",\"wing\":\"w\",\"room\":\"test\"}",
			"{\"kind\":\"rule\",\"text\":\"Regola inventata\",\"quote\":\"Answer to Mai\",\"wing\":\"w\",\"room\":\"test\"}",
			"{\"kind\":\"preference\",\"text\":\"Preferenza inventata\",\"quote\":\"mai detto\",\"wing\":\"w\",\"room\":\"test\"}",
			"{\"kind\":\"fact\",\"text\":\"Fatto senza citazione vera\",\"quote\":\"mai detto\",\"wing\":\"w\",\"room\":\"test\"}",
			"{\"kind\":\"fact\",\"text\":\"La password è gatto42\",\"wing\":\"w\",\"room\":\"test\"}",
		}, ",") + "]}", nil
	}
	rig.expect("reading", "Il")
	found := map[string]memory.Drawer{}
	for _, drawer := range recall(t, memory.Scope{Project: "a"}, memory.Query{}).Memories {
		found[drawer.Text] = drawer
	}
	port, brief, rule, plain := found["Il server usa la porta 9090"], found["Risposte brevi"], found["Mai sleep"], found["Fatto senza citazione vera"]
	if len(found) != 4 || port.ID != known.ID || port.Previous != known.Text || strings.Join(port.Chats, " ") != "old chat" {
		t.Fatalf("found = %+v", found)
	}
	if brief.Project != "" || brief.Pending || !rule.Pending || plain.Kind != "fact" || plain.Quote != "" || !strings.HasPrefix(brief.UpdatedAt, "2026-12-30") {
		t.Fatalf("found = %+v", found)
	}
	if status := rig.status(); status.Saved != 4 {
		t.Fatalf("status = %+v", status)
	}
}

func TestChatDigests(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	session := talk("chat", captureNow, "one", "two")
	session.ModelProvider, session.ModelID = "", ""
	session.Messages[1].Provider, session.Messages[1].Model = "p", "first"
	session.Messages[3].Provider, session.Messages[3].Model = "q", "last"
	session.Messages = append(session.Messages, chatstore.Message{Role: "user", Content: "tool_result(x)", CreatedAt: captureNow})
	if err := chatstore.WriteSession("a", session); err != nil {
		t.Fatal(err)
	}
	digests, err := chatstore.ListDigests(t.Context())
	if err != nil || len(digests) != 1 {
		t.Fatalf("digests = %+v, %v", digests, err)
	}
	got := digests[0]
	if got.Project != "a" || got.Session.ID != "chat" || got.Session.Title != "Chat chat" || got.Questions != 2 || got.Session.ModelProvider != "q" || got.Session.ModelID != "last" {
		t.Fatalf("digest = %+v, %+v", got, got.Session)
	}
	stored, err := chatstore.ReadSession("a", "chat")
	if err != nil || !chatstore.SessionActivityTime(got.Session).Equal(chatstore.SessionActivityTime(stored)) {
		t.Fatalf("activity = %v, %v, %v", chatstore.SessionActivityTime(got.Session), chatstore.SessionActivityTime(stored), err)
	}
}
