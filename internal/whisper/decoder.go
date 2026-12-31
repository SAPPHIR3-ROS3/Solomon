package whisper

import (
	"context"
	"math"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/neural"
)

type textMemory struct {
	keys, values [][]float32
}

type step struct {
	token    int
	position int
	memory   *textMemory
}

func (m *Model) newTextMemory() *textMemory {
	memory := &textMemory{}
	for range m.decoder {
		memory.keys = append(memory.keys, make([]float32, m.shape.TextContext*m.shape.TextState))
		memory.values = append(memory.values, make([]float32, m.shape.TextContext*m.shape.TextState))
	}
	return memory
}

func (t *textMemory) copyFrom(other *textMemory, size int) {
	for i := range t.keys {
		copy(t.keys[i][:size], other.keys[i])
		copy(t.values[i][:size], other.values[i])
	}
}

func (m *Model) decode(ctx context.Context, steps []step, audio *crossMemory, lastOnly bool, threads int) ([]float32, error) {
	size, heads := int(m.shape.TextState), int(m.shape.TextHeads)
	x := make([]float32, len(steps)*size)
	for i, s := range steps {
		m.embedding.Row(x[i*size:][:size], s.token)
		neural.Add(x[i*size:][:size], m.textPosition[s.position*size:])
	}
	normed, out := make([]float32, len(x)), make([]float32, len(x))
	query, key, value := make([]float32, len(x)), make([]float32, len(x)), make([]float32, len(x))
	wide := make([]float32, 4*len(x))
	for i := range m.decoder {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		l := &m.decoder[i]
		l.self.norm.apply(normed, x)
		l.self.query.apply(query, normed, threads)
		l.self.key.apply(key, normed, threads)
		l.self.value.apply(value, normed, threads)
		for j, s := range steps {
			copy(s.memory.keys[i][s.position*size:][:size], key[j*size:])
			copy(s.memory.values[i][s.position*size:][:size], value[j*size:])
		}
		neural.Parallel(threads, len(steps), func(first, last int) {
			for j := first; j < last; j++ {
				s := steps[j]
				attendPast(out[j*size:][:size], query[j*size:][:size], s.memory.keys[i], s.memory.values[i], s.position+1, heads)
			}
		})
		l.self.last.apply(normed, out, threads)
		neural.Add(x, normed)

		l.cross.norm.apply(normed, x)
		l.cross.query.apply(query, normed, threads)
		attendAll(out, query, audio.keys[i], audio.values[i], size, heads, threads)
		l.cross.last.apply(normed, out, threads)
		neural.Add(x, normed)
		l.feedForward(x, normed, wide, threads)
	}
	if lastOnly {
		x = x[len(x)-size:]
	}
	m.decoderNorm.apply(normed[:len(x)], x)
	logits := make([]float32, len(x)/size*m.embedding.Rows)
	m.embedding.Mul(logits, normed[:len(x)], threads)
	return logits, nil
}

func attendPast(dst, query, keys, values []float32, count, heads int) {
	size := len(query)
	width := size / heads
	scale := float32(1 / math.Sqrt(float64(width)))
	weights := make([]float32, count)
	clear(dst)
	for h := range heads {
		q, out := query[h*width:][:width], dst[h*width:][:width]
		for i := range weights {
			weights[i] = neural.Dot(q, keys[i*size+h*width:][:width]) * scale
		}
		neural.Softmax(weights)
		for i, weight := range weights {
			for j, v := range values[i*size+h*width:][:width] {
				out[j] += weight * v
			}
		}
	}
}
