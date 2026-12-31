package test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/embedding"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/capture"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/meaning"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/neural"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vectors"
)

type topicEmbedder struct {
	topics   [][]string
	prepared int
	embedded int
	seen     []string
	err      error
	halfway  func()
}

func (e *topicEmbedder) Model() string { return "topics" }

func (e *topicEmbedder) Stop() {}

func (e *topicEmbedder) Prepare(ctx context.Context, progress func(percent int)) error {
	e.prepared++
	for _, percent := range []int{0, 51, 55} {
		progress(percent)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e.halfway != nil {
			e.halfway()
		}
		if status, err := memory.ReadMeaning(ctx); err == nil {
			e.seen = append(e.seen, status.State)
		}
	}
	return e.err
}

func (e *topicEmbedder) Document(ctx context.Context, _, text string) ([]float32, error) {
	e.embedded++
	return e.Question(ctx, text)
}

func (e *topicEmbedder) Question(_ context.Context, text string) ([]float32, error) {
	vector := make([]float32, vectors.Size)
	vector[len(e.topics)] = 0.1
	for index, words := range e.topics {
		for _, word := range words {
			if strings.Contains(strings.ToLower(text), word) {
				vector[index] = 1
			}
		}
	}
	embedding.Unit(vector)
	return vector, e.err
}

func useTopics(t *testing.T) (*topicEmbedder, *meaning.Index, *config.Root) {
	t.Helper()
	setSolomonHome(t, t.TempDir())
	embedder := &topicEmbedder{topics: [][]string{{"chat", "conversazion"}, {"gatto", "animale"}, {"porta", "socket"}}}
	previous := vectors.Default
	vectors.Default = embedder
	t.Cleanup(func() { vectors.Default = previous })
	enabled := true
	cfg := &config.Root{Memory: config.MemorySettings{ByMeaning: &enabled}}
	return embedder, &meaning.Index{Config: func(bool) (*config.Root, error) { return cfg, nil }}, cfg
}

func step(t *testing.T, index *meaning.Index, state string) memory.Meaning {
	t.Helper()
	err := index.Step(t.Context())
	status, readErr := memory.ReadMeaning(t.Context())
	if readErr != nil || status.State != state || (err != nil) != (state == memory.MeaningFailed) {
		t.Fatalf("meaning = %+v, %v, %v; want %s", status, err, readErr, state)
	}
	return status
}

func TestMemorySearchByMeaning(t *testing.T) {
	embedder, index, cfg := useTopics(t)
	*cfg.Memory.ByMeaning = false
	step(t, index, memory.MeaningOff)
	here := memory.Scope{Project: "a"}
	chats := save(t, "a", "one", memory.Entry{Text: "Le chat stanno in SQLite", Room: "storage"})
	save(t, "a", "one", memory.Entry{Text: "Il gatto mangia alle otto", Room: "casa"})
	save(t, "b", "two", memory.Entry{Text: "Le chat di un altro progetto", Room: "storage"})
	if found := texts(recall(t, here, memory.Query{Text: "conversazioni"})); found != "" || embedder.prepared+embedder.embedded != 0 {
		t.Fatalf("used while off: %q, %+v", found, embedder)
	}

	*cfg.Memory.ByMeaning = true
	step(t, index, memory.MeaningReady)
	if embedder.prepared != 1 || embedder.embedded != 3 || !slices.Contains(embedder.seen, memory.MeaningDownloading) {
		t.Fatalf("first index: %+v", embedder)
	}
	found := recall(t, here, memory.Query{Text: "conversazioni", Limit: 1})
	if texts(found) != "Le chat stanno in SQLite" || found.Memories[0].Why != "similar meaning" {
		t.Fatalf("by meaning: %+v", found.Memories)
	}
	found = recall(t, here, memory.Query{Text: "otto conversazioni sulle chat"})
	if texts(found) != "Le chat stanno in SQLite | Il gatto mangia alle otto" || found.Memories[0].Why != "matches chat, similar meaning" {
		t.Fatalf("words and meaning: %+v", found.Memories)
	}
	if got := relevant(t, "a", "parliamo di una conversazione"); got != "Le chat stanno in SQLite" {
		t.Fatalf("in the prompt: %q", got)
	}
	if got := relevant(t, "a", "grazie, continua pure"); got != "" {
		t.Fatalf("unrelated message: %q", got)
	}
	save(t, "a", "one", memory.Entry{Kind: "rule", Text: "Mai cancellare una chat", Room: "storage"})
	if _, err := memory.Edit(t.Context(), chats.ID, memory.Entry{Kind: "fact", Text: "Il server usa la porta 9090", Wing: "w", Room: "storage"}); err != nil {
		t.Fatal(err)
	}
	if got := texts(recall(t, here, memory.Query{Text: "socket"})); got != "" {
		t.Fatalf("outdated vector: %q", got)
	}
	step(t, index, memory.MeaningReady)
	if embedder.prepared != 1 || embedder.embedded != 5 {
		t.Fatalf("second index: %+v", embedder)
	}
	if got := texts(recall(t, here, memory.Query{Text: "socket"})); got != "Il server usa la porta 9090" {
		t.Fatalf("new vector: %q", got)
	}
	if got := relevant(t, "a", "parliamo di una conversazione"); got != "" {
		t.Fatalf("a rule without approval reached the prompt: %q", got)
	}
	if err := memory.Forget(t.Context(), here, chats.ID); err != nil {
		t.Fatal(err)
	}
	if got := texts(recall(t, here, memory.Query{Text: "socket"})); got != "" {
		t.Fatalf("deleted memory: %q", got)
	}
	*cfg.Memory.ByMeaning = false
	step(t, index, memory.MeaningOff)
	if got := texts(recall(t, here, memory.Query{Text: "animale"})); got != "" {
		t.Fatalf("used after turning it off: %q", got)
	}
}

func TestMemorySearchByMeaningStopsTheDownload(t *testing.T) {
	embedder, index, cfg := useTopics(t)
	embedder.halfway = func() { *cfg.Memory.ByMeaning = false }
	step(t, index, memory.MeaningDownloading)
	if len(embedder.seen) != 1 {
		t.Fatalf("the download went on: %+v", embedder)
	}
	step(t, index, memory.MeaningOff)
}

func TestMemorySearchByMeaningFallsBackToWords(t *testing.T) {
	embedder, index, _ := useTopics(t)
	save(t, "a", "one", memory.Entry{Text: "Le chat stanno in SQLite", Room: "storage"})
	embedder.err = errors.New("no space left")
	if status := step(t, index, memory.MeaningFailed); status.Problem != "no space left" {
		t.Fatalf("status = %+v", status)
	}
	embedder.err = nil
	step(t, index, memory.MeaningReady)
	embedder.err = errors.New("broken model")
	if got := texts(recall(t, memory.Scope{Project: "a"}, memory.Query{Text: "sqlite"})); got != "Le chat stanno in SQLite" {
		t.Fatalf("words = %q", got)
	}
	status, err := capture.ReadStatus(t.Context())
	if err != nil || status.Meaning.State != memory.MeaningFailed || status.Meaning.Problem != "broken model" {
		t.Fatalf("status = %+v, %v", status, err)
	}
	embedder.err = nil
	step(t, index, memory.MeaningReady)
	if embedder.prepared != 3 {
		t.Fatalf("the model was not checked again: %+v", embedder)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := memory.Recall(canceled, memory.Scope{Project: "a"}, memory.Query{Text: "sqlite"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %v", err)
	}
	step(t, index, memory.MeaningReady)
}

func TestMemoryDatabaseUpgrade(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	save(t, "a", "one", memory.Entry{Text: "Le chat stanno in SQLite", Room: "storage"})
	db, err := database.Open(t.Context(), home, database.Memory)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DROP TRIGGER drawer_vector_outdated; DROP TABLE drawer_vector; DROP TABLE meaning; DROP TABLE capture; DROP TABLE capture_status; DROP TABLE capture_urgent; DROP TABLE review; PRAGMA user_version = 1"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if got := texts(recall(t, memory.Scope{Project: "a"}, memory.Query{Text: "sqlite"})); got != "Le chat stanno in SQLite" {
		t.Fatalf("after the upgrade: %q", got)
	}
	if err := memory.SetUrgent(t.Context(), 3); err != nil {
		t.Fatal(err)
	}
	if err := memory.SaveMeaning(t.Context(), memory.Meaning{State: memory.MeaningReady}); err != nil {
		t.Fatal(err)
	}
}

func TestEmbeddingWorker(t *testing.T) {
	path := writeRandomEmbeddingModel(t)
	model := loadEmbedding(t, path)
	short := func(text string) []float32 {
		vector := embed(t, model, text, 2)
		embedding.Unit(vector)
		return vector
	}
	text, _, _, _ := vectors.ReferenceForTest()
	marker := filepath.Join(t.TempDir(), "crashed")
	t.Setenv(speechCrashEnv, marker)
	worker := vectors.LocalForTest(path, short(text))
	defer worker.Stop()
	for range 2 {
		got, err := worker.Question(t.Context(), "hello")
		if err != nil {
			t.Fatal(err)
		}
		if likeness := neural.Dot(got, short("task: search result | query: hello")); likeness < 0.999 {
			t.Fatalf("likeness %g", likeness)
		}
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("the worker did not crash")
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := worker.Question(canceled, "hello"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %v", err)
	}
	if got, err := worker.Document(t.Context(), "room", "hello"); err != nil || len(got) != len(short(text)) {
		t.Fatalf("after a cancel: %d numbers, %v", len(got), err)
	}
	different := vectors.LocalForTest(path, nil)
	defer different.Stop()
	if err := different.Prepare(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "differ from those of the original model") {
		t.Fatalf("different vectors: %v", err)
	}
	missing := vectors.LocalForTest(filepath.Join(t.TempDir(), "missing.gguf"), nil)
	defer missing.Stop()
	if err := missing.Prepare(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "load the embedding model") {
		t.Fatalf("missing model: %v", err)
	}
}

func TestEmbeddingFindsMeaningWithTheRealModel(t *testing.T) {
	path := os.Getenv(realEmbeddingModelEnv)
	if path == "" {
		t.Skipf("set %s to embeddinggemma-2-Q8_0.gguf", realEmbeddingModelEnv)
	}
	model := loadEmbedding(t, path)
	_, neutral, question, document := vectors.ReferenceForTest()
	for prefix, want := range map[string][]float32{"task: search result | query: ": question, "title: none | text: ": document} {
		mean := make([]float32, vectors.Size)
		for _, text := range neutral {
			vector := embed(t, model, prefix+text, 8)[:vectors.Size]
			embedding.Unit(vector)
			for i, value := range vector {
				mean[i] += value
			}
		}
		embedding.Unit(mean)
		known := slices.Clone(want)
		embedding.Unit(known)
		if likeness := neural.Dot(mean, known); likeness < 0.999 {
			t.Errorf("%q: common part %g", prefix, likeness)
		}
	}
	_, index, _ := useTopics(t)
	vectors.Default = vectors.LocalForTest(path, nil)
	defer vectors.Default.Stop()
	for room, text := range map[string]string{"storage": "Le chat si salvano in SQLite dentro la cartella dell'utente", "pets": "Il gatto di casa si chiama Micio", "travel": "Il volo per Lisbona parte il 3 marzo", "gui": "The sidebar groups chats by project"} {
		save(t, "a", "one", memory.Entry{Text: text, Room: room})
	}
	step(t, index, memory.MeaningReady)
	for asked, want := range map[string]string{
		"where are conversations stored": "Le chat si salvano in SQLite dentro la cartella dell'utente",
		"come si chiama il mio animale":  "Il gatto di casa si chiama Micio",
		"quando vado in Portogallo":      "Il volo per Lisbona parte il 3 marzo",
	} {
		if got := relevant(t, "a", asked); !strings.HasPrefix(got, want) {
			t.Errorf("%q: %q", asked, got)
		}
	}
	for _, asked := range []string{"quanto fa 12 per 7", "explain quicksort", "scrivi una poesia sul mare"} {
		if got := relevant(t, "a", asked); got != "" {
			t.Errorf("%q: %q", asked, got)
		}
	}
}
