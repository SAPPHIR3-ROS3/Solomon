package embedding

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/neural"
)

const (
	MaxTokens    = 2048
	architecture = "gemma-embedding2"
	normEpsilon  = 1e-6
	rowTile      = 32
)

type attention struct {
	query, key, value, last *neural.Packed
	queryNorm, keyNorm      []float32
	width, keyHeads, reach  int
	base                    float64
}

type layer struct {
	attention
	gate, up, down, inputGate, inputLast             *neural.Packed
	before, after, beforeFeed, afterFeed, afterInput []float32
	scale                                            float32
}

type Model struct {
	file        *os.File
	tokens      *tokenizer
	words       tensor
	size, heads int
	layers      []layer
	inputs      []float32
	inputNorm   []float32
	norm        []float32
	output      *neural.Packed
}

func Load(path string) (*Model, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	model, err := read(file)
	if err != nil {
		file.Close()
	}
	return model, err
}

func (m *Model) Close() error { return m.file.Close() }

func read(file *os.File) (*Model, error) {
	g, err := openGGUF(file)
	if err != nil {
		return nil, err
	}
	if names := g.texts["general.architecture"]; len(names) != 1 || names[0] != architecture {
		return nil, fmt.Errorf("%w: unexpected architecture", ErrModel)
	}
	setting := func(name string) int { return g.setting(architecture + "." + name) }
	size, heads, feed := setting("embedding_length"), setting("attention.head_count"), setting("feed_forward_length")
	wide, narrow := setting("attention.key_length"), setting("attention.key_length_swa")
	reach, base, nearBase := setting("attention.sliding_window")/2, setting("rope.freq_base"), setting("rope.freq_base_swa")
	count, inputSize, outputs := setting("block_count"), setting("embedding_length_per_layer_input"), setting("embedding_length_out")
	keyHeads, near := g.numbers[architecture+".attention.head_count_kv"], g.numbers[architecture+".attention.sliding_window_pattern"]
	if size%neural.BlockSize != 0 || inputSize != size || len(keyHeads) != count || len(near) != count {
		g.fail("unexpected layout")
	}
	m := &Model{file: file, tokens: newTokenizer(g), size: size, heads: heads, layers: make([]layer, count)}
	if g.err != nil {
		return nil, fmt.Errorf("%w: %w", ErrModel, g.err)
	}
	m.words = g.tensors["token_embd.weight"]
	if m.words.kind != typeQ8 || m.words.cols != size || m.words.rows != len(g.texts["tokenizer.ggml.tokens"]) {
		g.fail("unexpected vocabulary")
	}
	m.inputs = g.floats("per_layer_model_proj.weight", count*size, size)
	m.inputNorm = g.floats("per_layer_proj_norm.weight", 1, size)
	m.norm = g.floats("output_norm.weight", 1, size)
	m.output = g.packed("output.weight", outputs, size)
	for i := range m.layers {
		name := func(part string) string { return fmt.Sprintf("blk.%d.%s.weight", i, part) }
		l := &m.layers[i]
		l.width, l.keyHeads, l.reach, l.base = wide, int(keyHeads[i]), MaxTokens, float64(base)
		if near[i] != 0 {
			l.width, l.reach, l.base = narrow, reach, float64(nearBase)
		}
		if l.keyHeads < 1 || heads%l.keyHeads != 0 {
			g.fail("unexpected heads")
			break
		}
		l.query = g.packed(name("attn_q"), heads*l.width, size)
		l.key = g.packed(name("attn_k"), l.keyHeads*l.width, size)
		l.value = g.packed(name("attn_v"), l.keyHeads*l.width, size)
		l.last = g.packed(name("attn_output"), size, heads*l.width)
		l.queryNorm, l.keyNorm = g.floats(name("attn_q_norm"), 1, l.width), g.floats(name("attn_k_norm"), 1, l.width)
		l.gate, l.up, l.down = g.packed(name("ffn_gate"), feed, size), g.packed(name("ffn_up"), feed, size), g.packed(name("ffn_down"), size, feed)
		l.inputGate, l.inputLast = g.packed(name("inp_gate"), size, size), g.packed(name("proj"), size, size)
		l.before, l.after = g.floats(name("attn_norm"), 1, size), g.floats(name("post_attention_norm"), 1, size)
		l.beforeFeed, l.afterFeed = g.floats(name("ffn_norm"), 1, size), g.floats(name("post_ffw_norm"), 1, size)
		l.afterInput = g.floats(name("post_norm"), 1, size)
		if scale := g.floats(name("layer_output_scale"), 1, 1); g.err == nil {
			l.scale = scale[0]
		}
	}
	if g.err != nil {
		return nil, fmt.Errorf("%w: %w", ErrModel, g.err)
	}
	return m, nil
}

func (m *Model) lookup(dst []float32, id uint32) error {
	row := make([]byte, m.size/neural.BlockSize*neural.Q8Block)
	if _, err := m.file.ReadAt(row, m.words.offset+int64(id)*int64(len(row))); err != nil {
		return err
	}
	scale := float32(math.Sqrt(float64(m.size)))
	for i := range dst {
		block := row[i/neural.BlockSize*neural.Q8Block:]
		dst[i] = float32(int8(block[2+i%neural.BlockSize])) * neural.HalfToFloat(binary.LittleEndian.Uint16(block)) * scale
	}
	return nil
}

func (m *Model) Embed(ctx context.Context, text string, threads int) ([]float32, error) {
	ids, size := m.tokens.encode(text, MaxTokens), m.size
	words := make([]float32, len(ids)*size)
	for i, id := range ids {
		if err := m.lookup(words[i*size:][:size], id); err != nil {
			return nil, err
		}
	}
	x, inputs := append([]float32(nil), words...), make([]float32, len(words))
	for i := range words {
		words[i] /= float32(math.Sqrt(float64(size)))
	}
	for i := range m.layers {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		weights := m.inputs[i*size*size:][:size*size]
		neural.Parallel(threads, len(ids), func(first, last int) {
			part := inputs[first*size : last*size]
			neural.MulFloat(part, weights, words[first*size:last*size], size)
			normalize(part, part, m.inputNorm)
		})
		m.layers[i].apply(x, inputs, size, m.heads, threads)
	}
	normalize(x, x, m.norm)
	pooled := make([]float32, size)
	neural.AddEachRow(pooled, x)
	vector := make([]float32, m.output.Rows)
	m.output.Mul(vector, pooled, 1)
	Unit(vector)
	return vector, nil
}

func Unit(vector []float32) {
	scale := float32(1 / math.Sqrt(float64(neural.Dot(vector, vector))))
	for i := range vector {
		vector[i] *= scale
	}
}

func (l *layer) apply(x, inputs []float32, size, heads, threads int) {
	work, out := make([]float32, len(x)), make([]float32, len(x))
	finish := func(norm []float32) {
		neural.Parallel(threads, len(x)/size, func(first, last int) {
			part := out[first*size : last*size]
			normalize(part, part, norm)
			neural.Add(x[first*size:last*size], part)
		})
	}
	begin := func(norm []float32) {
		neural.Parallel(threads, len(x)/size, func(first, last int) { normalize(work[first*size:last*size], x[first*size:last*size], norm) })
	}
	begin(l.before)
	l.attend(out, work, size, heads, threads)
	finish(l.after)
	begin(l.beforeFeed)
	gate, up := make([]float32, len(x)/size*l.gate.Rows), make([]float32, len(x)/size*l.up.Rows)
	l.gate.Mul(gate, work, threads)
	l.up.Mul(up, work, threads)
	blend(gate, up, threads)
	l.down.Mul(out, gate, threads)
	finish(l.afterFeed)
	l.inputGate.Mul(work, x, threads)
	blend(work, inputs, threads)
	l.inputLast.Mul(out, work, threads)
	finish(l.afterInput)
	for i := range x {
		x[i] *= l.scale
	}
}

func blend(gate, values []float32, threads int) {
	neural.Parallel(threads, len(gate)/neural.BlockSize, func(first, last int) {
		part, other := gate[first*neural.BlockSize:last*neural.BlockSize], values[first*neural.BlockSize:last*neural.BlockSize]
		neural.Gelu(part)
		for i := range part {
			part[i] *= other[i]
		}
	})
}

func normalize(dst, src, weight []float32) {
	size := len(weight)
	for start := 0; start < len(src); start += size {
		in, out := src[start:start+size], dst[start:start+size]
		scale := float32(1 / math.Sqrt(float64(neural.Dot(in, in))/float64(size)+normEpsilon))
		for i, value := range in {
			out[i] = value * scale * weight[i]
		}
	}
}
