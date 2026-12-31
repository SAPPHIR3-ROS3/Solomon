package test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/localmodel"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/neural"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/speech"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/video"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/whisper"
)

const realSpeechModelEnv = "SOLOMON_TEST_SPEECH_MODEL"

func requireSpeechModel(t *testing.T) {
	t.Helper()
	path := os.Getenv(realSpeechModelEnv)
	if path == "" {
		t.Skipf("set %s to a ggml-base-q5_1.bin file", realSpeechModelEnv)
	}
	t.Setenv(speech.ModelEnv, path)
}

func writeRandomSpeechModel(t *testing.T) string {
	t.Helper()
	const size, vocab, mels, bins = 32, 51865, 80, 201
	random := rand.New(rand.NewSource(1))
	var out bytes.Buffer
	write := func(values ...int32) { _ = binary.Write(&out, binary.LittleEndian, values) }
	write(0x67676d6c, vocab, 1500, size, 2, 1, 448, size, 2, 1, mels, 9, mels, bins)
	for range mels * bins {
		_ = binary.Write(&out, binary.LittleEndian, float32(0.01))
	}
	write(50257)
	for i := range 50257 {
		word := " w"
		if i == 220 {
			word = " "
		}
		write(int32(len(word)))
		out.WriteString(word)
	}
	add := func(name string, kind int32, dims ...int32) {
		write(int32(len(dims)), int32(len(name)), kind)
		write(dims...)
		out.WriteString(name)
		items := 1
		for _, dim := range dims {
			items *= int(dim)
		}
		if kind == 7 {
			for range items / 32 {
				_ = binary.Write(&out, binary.LittleEndian, []uint16{0x2000, 0xb000})
				block := make([]byte, 20)
				random.Read(block)
				out.Write(block)
			}
			return
		}
		for range items {
			_ = binary.Write(&out, binary.LittleEndian, float32(random.NormFloat64()*0.1))
		}
	}
	pair := func(name string, rows, cols int32) {
		add(name+".weight", 7, cols, rows)
		add(name+".bias", 0, rows)
	}
	norm := func(name string) {
		add(name+".weight", 0, size)
		add(name+".bias", 0, size)
	}
	attention := func(name string) {
		norm(name + "_ln")
		pair(name+".query", size, size)
		add(name+".key.weight", 7, size, size)
		pair(name+".value", size, size)
		pair(name+".out", size, size)
	}
	block := func(name string) {
		attention(name + "attn")
		norm(name + "mlp_ln")
		pair(name+"mlp.0", 4*size, size)
		pair(name+"mlp.2", size, 4*size)
	}
	add("encoder.positional_embedding", 0, size, 1500)
	add("encoder.conv1.weight", 0, 3, mels, size)
	add("encoder.conv1.bias", 0, 1, size)
	add("encoder.conv2.weight", 0, 3, size, size)
	add("encoder.conv2.bias", 0, 1, size)
	norm("encoder.ln_post")
	block("encoder.blocks.0.")
	add("decoder.positional_embedding", 0, size, 448)
	add("decoder.token_embedding.weight", 7, size, vocab)
	norm("decoder.ln")
	block("decoder.blocks.0.")
	attention("decoder.blocks.0.cross_attn")
	path := filepath.Join(t.TempDir(), "model.bin")
	if err := os.WriteFile(path, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func toneSamples(length time.Duration) []float32 {
	samples := make([]float32, int(length.Seconds()*speech.SampleRate))
	for i := range samples {
		samples[i] = float32(0.3 * math.Sin(float64(i)*0.17))
	}
	return samples
}

func TestSpeechEngineIsDeterministic(t *testing.T) {
	model, err := whisper.Load(writeRandomSpeechModel(t))
	if err != nil {
		t.Fatal(err)
	}
	samples := toneSamples(2 * time.Second)
	first, err := model.Transcribe(context.Background(), samples, 1)
	if err != nil {
		t.Fatal(err)
	}
	second, err := model.Transcribe(context.Background(), samples, 4)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(first)
	b, _ := json.Marshal(second)
	if first.Language == "" || !bytes.Equal(a, b) {
		t.Fatalf("one thread %.200s, four threads %.200s", a, b)
	}
	if silent, err := model.Transcribe(context.Background(), make([]float32, 3*speech.SampleRate), 2); err != nil || len(silent.Segments) != 0 {
		t.Fatalf("silence gave %+v, %v", silent, err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := model.Transcribe(canceled, samples, 2); err != context.Canceled {
		t.Fatalf("canceled: %v", err)
	}
}

func TestSpeechVectorsMatchPlainCode(t *testing.T) {
	if !neural.Vectors() {
		t.Skip("no vector instructions on this processor")
	}
	for seed := range int64(20) {
		fast := neural.KernelsForTest(seed)
		restore := neural.DisableVectors()
		plain := neural.KernelsForTest(seed)
		restore()
		for name, want := range plain {
			largest := 0.0
			for _, value := range want {
				largest = max(largest, math.Abs(float64(value)))
			}
			for i, got := range fast[name] {
				if difference := math.Abs(float64(got - want[i])); !(difference <= largest*1e-5) {
					t.Fatalf("seed %d, %s[%d] = %g, want %g", seed, name, i, got, want[i])
				}
			}
		}
	}
}

const speechCrashEnv = "SOLOMON_TEST_SPEECH_CRASH"

func crashSpeechWorker() {
	marker := os.Getenv(speechCrashEnv)
	if _, err := os.Stat(marker); err == nil {
		return
	}
	_ = os.WriteFile(marker, nil, 0o600)
	fmt.Fprintln(os.Stderr, "SIGILL: illegal instruction")
	os.Exit(2)
}

func TestSpeechWorkerCrashIsContained(t *testing.T) {
	t.Setenv(speech.ModelEnv, writeRandomSpeechModel(t))
	marker := filepath.Join(t.TempDir(), "crashed")
	t.Setenv(speechCrashEnv, marker)
	transcript, err := video.Transcribe(context.Background(), videoFixture("speech.mp4"), 0, 0)
	if err != nil || transcript.Language == "" {
		t.Fatalf("no second attempt: %+v, %v", transcript, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("the worker did not crash")
	}
	t.Setenv(speechCrashEnv, filepath.Join(t.TempDir(), "missing", "crashed"))
	if _, err := video.Transcribe(context.Background(), videoFixture("speech.mp4"), 0, 0); err == nil || !strings.Contains(err.Error(), "speech worker stopped") {
		t.Fatalf("crash error = %v", err)
	}
}

func TestSpeechWorkerStopsWhenCanceled(t *testing.T) {
	t.Setenv(speech.ModelEnv, writeRandomSpeechModel(t))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := video.Transcribe(ctx, videoFixture("speech.mp4"), 0, 0); err != context.Canceled {
		t.Fatalf("canceled: %v", err)
	}
}

func TestSpeechModelRejectsDamagedFiles(t *testing.T) {
	path := writeRandomSpeechModel(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for name, damaged := range map[string][]byte{
		"empty": nil, "text": []byte("not a model"), "header": data[:30], "half": data[:len(data)/2], "tail": data[:len(data)-5],
	} {
		if err := os.WriteFile(path, damaged, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := whisper.Load(path); err == nil {
			t.Fatalf("%s model was accepted", name)
		}
	}
}

func TestSpeechModelDownload(t *testing.T) {
	content := []byte("model bytes")
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = w.Write(content)
	}))
	defer server.Close()
	hash := sha256.Sum256(content)
	source := localmodel.Source{URL: server.URL, Name: "model.bin", Bytes: int64(len(content)), Hash: hex.EncodeToString(hash[:])}
	dir := filepath.Join(t.TempDir(), "speech")
	for range 2 {
		path, err := localmodel.Fetch(context.Background(), source, dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		if saved, _ := os.ReadFile(path); !bytes.Equal(saved, content) {
			t.Fatalf("saved %q", saved)
		}
	}
	if requests != 1 {
		t.Fatalf("%d downloads", requests)
	}
	source.Name, source.Hash = "other.bin", strings.Repeat("0", 64)
	if _, err := localmodel.Fetch(context.Background(), source, dir, nil); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("wrong checksum: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("leftovers: %v", entries)
	}
}

func TestVideoTranscriptIsSavedAndRemoved(t *testing.T) {
	t.Setenv(speech.ModelEnv, writeRandomSpeechModel(t))
	path := filepath.Join(t.TempDir(), "clip.mp4")
	copyVideoFixture(t, "speech.mp4", path)
	video.StartTranscript(path)
	transcript, err := video.Transcribe(context.Background(), path, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if transcript.Language == "" || transcript.End < 10*time.Second || video.DescribeTranscript(path) != transcript.Describe() {
		t.Fatalf("transcript %+v", transcript)
	}
	if _, err := os.Stat(path + ".speech.json"); err != nil {
		t.Fatal(err)
	}
	if err := video.RemoveSheets(path); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Fatalf("leftovers: %v", entries)
	}
}

func TestSpeechTranscriptWithRealModel(t *testing.T) {
	requireSpeechModel(t)
	const words = "ask not what your country can do for you"
	transcript, err := video.Transcribe(context.Background(), videoFixture("speech.mp4"), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if text := transcript.Describe(); transcript.Language != "en" || !strings.Contains(text, words) {
		t.Fatal(text)
	}
	part, err := video.Transcribe(context.Background(), videoFixture("speech.mp4"), 7500*time.Millisecond, 0)
	if err != nil {
		t.Fatal(err)
	}
	if text := part.Describe(); len(part.Segments) == 0 || part.Segments[0].Start < 7*time.Second || !strings.Contains(text, "what you can do for your country") {
		t.Fatal(text)
	}
	source := `package main
import ("sdk"; "strings")
func main() {
 text, err := sdk.TranscribeVideo("clip.mp4", 0, 0, "listen to clip")
 if err != nil { panic(err) }
 if !strings.Contains(text, "` + words + `") { panic(text) }
}`
	args, _ := json.Marshal(map[string]string{"source": source, "intent": "listen"})
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: []llm.AssistantTurnResult{
		{ToolCalls: []llm.AssistantToolCall{{ID: "speech", Name: "orchestrate", Arguments: string(args)}}},
		{Content: "heard"},
	}}
	rt := newTurnLoopRuntime(t, backend, nil, func(r *agentruntime.Runtime) {
		copyVideoFixture(t, "speech.mp4", filepath.Join(r.ProjRoot, "clip.mp4"))
	})
	if err := rt.RunAgentTurnsForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, message := range rt.Session.Messages {
		if message.Role == "tool" && strings.Contains(message.Content, "panic") {
			t.Fatal(message.Content)
		}
	}
}
