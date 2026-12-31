package test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/embedding"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/neural"
)

const realEmbeddingModelEnv = "SOLOMON_TEST_EMBEDDING_MODEL"

func writeRandomEmbeddingModel(t *testing.T) string {
	t.Helper()
	const size, feed, wide, narrow, outputs = 32, 64, 32, 16, 64
	random := rand.New(rand.NewSource(1))
	var head, body bytes.Buffer
	write := func(values ...any) {
		for _, value := range values {
			if text, ok := value.(string); ok {
				_ = binary.Write(&head, binary.LittleEndian, uint64(len(text)))
				head.WriteString(text)
				continue
			}
			_ = binary.Write(&head, binary.LittleEndian, value)
		}
	}
	words := []string{"<pad>", "<eos>", "<bos>"}
	for value := range 256 {
		words = append(words, fmt.Sprintf("<0x%02X>", value))
	}
	words = append(words, "a", "b", "c", "\u2581", "ab", "abc", "bc", "\u2581ab")
	merges := []string{"b c", "a b", "\u2581 ab", "ab c"}
	settings := map[string]uint32{
		"embedding_length": size, "attention.head_count": 4, "feed_forward_length": feed, "attention.key_length": wide,
		"attention.key_length_swa": narrow, "attention.sliding_window": 4, "rope.freq_base": 1000, "rope.freq_base_swa": 100,
		"block_count": 2, "embedding_length_per_layer_input": size, "embedding_length_out": outputs,
	}
	type part struct {
		name       string
		rows, cols int
		kind       uint32
	}
	parts := []part{
		{"token_embd", len(words), size, 8}, {"per_layer_model_proj", 2 * size, size, 30}, {"per_layer_proj_norm", 1, size, 0},
		{"output_norm", 1, size, 0}, {"output", outputs, size, 8},
	}
	for i, width := range []int{narrow, wide} {
		keys, name := (2-i)*width, fmt.Sprintf("blk.%d.", i)
		parts = append(parts, part{name + "attn_q", 4 * width, size, 8}, part{name + "attn_k", keys, size, 8}, part{name + "attn_v", keys, size, 8},
			part{name + "attn_output", size, 4 * width, 8}, part{name + "attn_q_norm", 1, width, 0}, part{name + "attn_k_norm", 1, width, 0},
			part{name + "ffn_gate", feed, size, 8}, part{name + "ffn_up", feed, size, 8}, part{name + "ffn_down", size, feed, 8},
			part{name + "inp_gate", size, size, 8}, part{name + "proj", size, size, 8}, part{name + "layer_output_scale", 1, 1, 0})
		for _, norm := range []string{"attn_norm", "post_attention_norm", "ffn_norm", "post_ffw_norm", "post_norm"} {
			parts = append(parts, part{name + norm, 1, size, 0})
		}
	}
	head.WriteString("GGUF")
	write(uint32(3), uint64(len(parts)), uint64(len(settings)+7))
	write("general.architecture", uint32(8), "gemma-embedding2")
	for name, value := range settings {
		write("gemma-embedding2."+name, uint32(4), value)
	}
	write("gemma-embedding2.attention.head_count_kv", uint32(9), uint32(5), uint64(2), int32(2), int32(1))
	write("gemma-embedding2.attention.sliding_window_pattern", uint32(9), uint32(7), uint64(2), true, false)
	for name, list := range map[string][]string{"tokens": words, "merges": merges} {
		write("tokenizer.ggml."+name, uint32(9), uint32(8), uint64(len(list)))
		for _, item := range list {
			write(item)
		}
	}
	write("tokenizer.ggml.bos_token_id", uint32(4), uint32(2), "tokenizer.ggml.eos_token_id", uint32(4), uint32(1))
	for _, item := range parts {
		write(item.name+".weight", uint32(2), uint64(item.cols), uint64(item.rows), item.kind, uint64(body.Len()))
		for i := range item.rows * item.cols {
			value := float32(random.NormFloat64() * 0.3)
			switch {
			case item.kind == 0:
				_ = binary.Write(&body, binary.LittleEndian, 1+value)
			case item.kind == 30:
				_ = binary.Write(&body, binary.LittleEndian, uint16(0x3e00+random.Intn(0x100)|random.Intn(2)<<15))
			case i%32 == 0:
				_ = binary.Write(&body, binary.LittleEndian, uint16(0x1800))
				fallthrough
			default:
				body.WriteByte(byte(int8(random.Intn(255) - 127)))
			}
		}
		body.Write(make([]byte, -body.Len()&31))
	}
	head.Write(make([]byte, -head.Len()&31))
	path := filepath.Join(t.TempDir(), "model.gguf")
	if err := os.WriteFile(path, append(head.Bytes(), body.Bytes()...), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func loadEmbedding(t *testing.T, path string) *embedding.Model {
	t.Helper()
	model, err := embedding.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { model.Close() })
	return model
}

func embed(t *testing.T, model *embedding.Model, text string, threads int) []float32 {
	t.Helper()
	vector, err := model.Embed(context.Background(), text, threads)
	if err != nil {
		t.Fatal(err)
	}
	return vector
}

func TestEmbeddingTokensFollowTheMergeOrder(t *testing.T) {
	model := loadEmbedding(t, writeRandomEmbeddingModel(t))
	const a, c, space, ab, bc, spaceAB = 259, 261, 262, 263, 265, 266
	for text, want := range map[string][]uint32{
		"": nil, "abc": {a, bc}, "ab": {ab}, " ab": {spaceAB}, " abc": {space, a, bc}, "ababc": {ab, a, bc}, "cé": {c, 3 + 0xc3, 3 + 0xa9},
		"\xff": {3 + 0xef, 3 + 0xbf, 3 + 0xbd}, "<bos>": {3 + '<', 260, 3 + 'o', 3 + 's', 3 + '>'},
	} {
		if got := model.TokensForTest(text); !slices.Equal(got, append(append([]uint32{2}, want...), 1)) {
			t.Errorf("%q gave %v", text, got)
		}
	}
	long := model.TokensForTest(string(bytes.Repeat([]byte("c"), 1<<20)))
	if len(long) != embedding.MaxTokens || long[len(long)-1] != 1 {
		t.Fatalf("long text gave %d tokens", len(long))
	}
}

func TestEmbeddingIsStableAcrossThreadsAndKernels(t *testing.T) {
	path := writeRandomEmbeddingModel(t)
	model := loadEmbedding(t, path)
	text := string(bytes.Repeat([]byte("abc ab cé "), 30))
	want := embed(t, model, text, 1)
	if !slices.Equal(want, embed(t, model, text, 4)) {
		t.Fatal("the result depends on the threads")
	}
	if likeness := neural.Dot(want, embed(t, model, "c", 1)); len(want) != 64 || likeness > 0.999 {
		t.Fatalf("%d numbers, different texts have likeness %g", len(want), likeness)
	}
	t.Cleanup(neural.DisableVectors())
	if likeness := neural.Dot(want, embed(t, loadEmbedding(t, path), text, 2)); likeness < 0.9999 {
		t.Fatalf("plain code gave likeness %g", likeness)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := model.Embed(canceled, text, 1); err != context.Canceled {
		t.Fatalf("canceled: %v", err)
	}
}

func TestEmbeddingModelRejectsDamagedFiles(t *testing.T) {
	path := writeRandomEmbeddingModel(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for name, damaged := range map[string][]byte{
		"empty": nil, "text": []byte("not a model"), "header": data[:30], "half": data[:len(data)/2], "tail": data[:len(data)-40],
		"other model": bytes.Replace(data, []byte("gemma-embedding2"), []byte("gemma-embedding3"), 1),
		"other layer": bytes.Replace(data, []byte("blk.1.attn_q."), []byte("blk.7.attn_q."), 1),
	} {
		if err := os.WriteFile(path, damaged, 0o600); err != nil {
			t.Fatal(err)
		}
		if model, err := embedding.Load(path); err == nil {
			model.Close()
			t.Errorf("%s model was accepted", name)
		}
	}
}

func TestEmbeddingMatchesTheOriginalModel(t *testing.T) {
	path := os.Getenv(realEmbeddingModelEnv)
	if path == "" {
		t.Skipf("set %s to embeddinggemma-2-Q8_0.gguf", realEmbeddingModelEnv)
	}
	data, err := os.ReadFile(filepath.Join("testdata", "embedding", "reference.json"))
	if err != nil {
		t.Fatal(err)
	}
	var references []struct {
		Text   string
		IDs    []uint32
		Vector []float32
	}
	if err := json.Unmarshal(data, &references); err != nil {
		t.Fatal(err)
	}
	model := loadEmbedding(t, path)
	for _, want := range references {
		if ids := model.TokensForTest(want.Text); !slices.Equal(ids, want.IDs) {
			t.Errorf("%.60q: tokens %v, want %v", want.Text, ids[:min(30, len(ids))], want.IDs[:min(30, len(want.IDs))])
		}
		vector := embed(t, model, want.Text, 8)[:len(want.Vector)]
		embedding.Unit(vector)
		if likeness := neural.Dot(vector, want.Vector); likeness < 0.999 {
			t.Errorf("%.60q: likeness %g", want.Text, likeness)
		}
	}
}
