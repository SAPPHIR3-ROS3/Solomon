package test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
)

const noMemories = "{\"memories\":[]}"

var captureNow = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

type readerBackend struct {
	turnScriptBackend
	asked  []llm.SimpleCompletionRequest
	answer func(llm.SimpleCompletionRequest) (string, error)
}

func (b *readerBackend) StreamText(_ context.Context, request llm.SimpleCompletionRequest, _ io.Writer, _ llm.StreamOpts) (string, llm.UsageStats, error) {
	b.asked = append(b.asked, request)
	if b.answer == nil {
		return noMemories, llm.UsageStats{}, nil
	}
	answer, err := b.answer(request)
	return answer, llm.UsageStats{}, err
}

func talk(id string, end time.Time, questions ...string) *chatstore.Session {
	session := &chatstore.Session{ID: id, Title: "Chat " + id, ModelProvider: "p", ModelID: "m"}
	at := end.Add(-time.Duration(2*len(questions)) * time.Minute)
	session.CreatedAt = at
	for _, question := range questions {
		for _, message := range []chatstore.Message{{Role: "user", Content: question}, {Role: "assistant", Content: "Answer to " + question}} {
			at = at.Add(time.Minute)
			message.CreatedAt = at
			session.Messages = append(session.Messages, message)
		}
	}
	session.LastMessageAt, session.LastUserMessageAt = at, at.Add(-time.Minute)
	return session
}

func readUntil(t *testing.T, project, chat string) memory.Progress {
	t.Helper()
	progress, err := memory.ReadProgress(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return progress[memory.ChatKey{Project: project, Chat: chat}]
}

func TestMemorySecretsAreRecognized(t *testing.T) {
	letters := strings.Repeat("aB3dE5gH", 5)
	for text, want := range map[string]bool{
		"the key is sk-" + letters:                    true,
		"usa ghp" + "_" + letters:                     true,
		"-----BEGIN OPENSSH " + "PRIVATE KEY-----":    true,
		"postgres://user:" + "hunter2@localhost/db":   true,
		"La password del server è gatto42":            true,
		"password: gatto42":                           true,
		"value " + letters:                            true,
		"Le password si salvano nel portachiavi":      false,
		"Il token scade dopo 30 giorni":               false,
		"commit 7b68412712fa4b5c9f0e7b68412712fa4b5c": false,
		"Usa la porta 8080 per il server":             false,
		"vedi https://example.com/a/b?c=1":            false,
	} {
		if got := memory.HasSecret(text); got != want {
			t.Errorf("HasSecret(%q) = %v", text, got)
		}
	}
	setSolomonHome(t, t.TempDir())
	if _, err := memory.Remember(t.Context(), memory.Origin{Project: "a", Chat: "one"}, memory.Entry{Kind: "fact", Text: "La password del server è gatto42", Wing: "w", Room: "r"}); err == nil {
		t.Fatal("a password was saved")
	}
}

func TestOlderChatDoesNotOverwriteNewerMemory(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	origin := func(chat string, days int) memory.Origin {
		return memory.Origin{Project: "a", Chat: chat, At: captureNow.AddDate(0, 0, -days)}
	}
	saved, err := memory.Remember(t.Context(), origin("middle", 5), memory.Entry{Kind: "fact", Text: "Port 8080", Wing: "w", Room: "r"})
	if err != nil || !strings.HasPrefix(saved.UpdatedAt, "2026-12-25") {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
	here := memory.Scope{Project: "a"}
	kept, err := memory.Update(t.Context(), here, origin("oldest", 9), saved.ID, memory.Entry{Text: "Port 7070"})
	if err != nil || kept.Text != "Port 8080" {
		t.Fatalf("older chat = %+v, %v", kept, err)
	}
	changed, err := memory.Update(t.Context(), here, origin("newest", 1), saved.ID, memory.Entry{Text: "Port 9090"})
	if err != nil || changed.Text != "Port 9090" || changed.Previous != "Port 8080" || strings.Join(changed.Chats, " ") != "middle oldest newest" {
		t.Fatalf("newer chat = %+v, %v", changed, err)
	}
}

func TestSummaryAlsoWritesMemories(t *testing.T) {
	const block = "<memories>{\"memories\":[{\"kind\":\"decision\",\"text\":\"Usiamo SQLite\",\"quote\":\"usiamo sqlite\",\"wing\":\"solomon\",\"room\":\"dati\"}]}</memories>"
	const open = "<memories>{\"memories\":[]}"
	for name, tc := range map[string]struct {
		answers  []string
		memories string
		read     bool
	}{
		"both":            {[]string{block + "\n\nThe summary."}, "Usiamo SQLite", true},
		"no block":        {[]string{"The summary."}, "", false},
		"broken block":    {[]string{"<memories>not json</memories>\nThe summary."}, "", false},
		"never closed":    {[]string{open + "\nThe summary."}, "", true},
		"only memories":   {[]string{block, "The summary."}, "Usiamo SQLite", true},
		"broken and open": {[]string{"<memories>{\"memories\":[{\"kind\"", "The summary."}, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			setSolomonHome(t, t.TempDir())
			session := talk("chat", captureNow, "Usiamo  SQLite", "ok")
			backend := &readerBackend{}
			backend.answer = func(llm.SimpleCompletionRequest) (string, error) {
				if len(backend.asked) > len(tc.answers) {
					return "", errors.New("asked too often")
				}
				return tc.answers[len(backend.asked)-1], nil
			}
			deps := testDeps(session)
			deps.Cfg.Memory.Capture = new(true)
			deps.Backend = backend
			body, err := commands.SummarizeBody(deps)
			if err != nil || !strings.Contains(body, "The summary.") || strings.Contains(body, "memories") || len(backend.asked) != len(tc.answers) {
				t.Fatalf("summary = %q, %v, %d requests", body, err, len(backend.asked))
			}
			if !strings.Contains(backend.asked[0].User, "Known memories") || len(backend.asked) == 2 && strings.Contains(backend.asked[1].User, "Known memories") {
				t.Fatal("the memories were asked at the wrong time")
			}
			if got := texts(recall(t, memory.Scope{Project: deps.ProjHex}, memory.Query{})); got != tc.memories {
				t.Fatalf("memories = %q", got)
			}
			if until := readUntil(t, deps.ProjHex, "chat").ReadUntil; until.Equal(captureNow) != tc.read {
				t.Fatalf("read until %v", until)
			}
		})
	}
}

func TestSummaryWithoutCapture(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	off := false
	for name, change := range map[string]func(*commands.Deps){
		"disabled":  func(d *commands.Deps) { d.Cfg.Memory.Capture = &off },
		"temporary": func(d *commands.Deps) { d.GetEphemeralSession = func() bool { return true } },
	} {
		backend := &readerBackend{answer: func(llm.SimpleCompletionRequest) (string, error) { return "The summary.", nil }}
		deps := testDeps(talk("chat", captureNow, "one", "two"))
		deps.Backend = backend
		change(&deps)
		if _, err := commands.SummarizeBody(deps); err != nil || strings.Contains(backend.asked[0].User, "Known memories") {
			t.Errorf("%s: memories were asked, %v", name, err)
		}
	}
}
