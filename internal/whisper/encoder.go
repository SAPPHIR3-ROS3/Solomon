package whisper

import (
	"context"
	"math"
)

const rowTile = 64

type crossMemory struct {
	keys, values [][]float32
}

func (c conv) apply(input []float32, channels, stride, threads int) []float32 {
	frames, size := len(input)/channels, len(c.bias)
	outputs := frames / stride
	out := make([]float32, outputs*size)
	parallel(threads, outputs, func(first, last int) {
		width := convWidth * channels
		gathered := make([]float32, width*(last-first))
		for at := first; at < last; at++ {
			for k := range convWidth {
				frame := at*stride + k - 1
				if frame < 0 || frame >= frames {
					continue
				}
				copy(gathered[(at-first)*width+k*channels:], input[frame*channels:][:channels])
			}
		}
		part := out[first*size : last*size]
		mulFloat(part, c.weight, gathered, width)
		addEach(part, c.bias)
		gelu(part)
	})
	return out
}

func (c conv) byFrame(channels int) conv {
	ordered := make([]float32, len(c.weight))
	for o := range len(c.bias) {
		row, out := c.weight[o*channels*convWidth:], ordered[o*channels*convWidth:]
		for i := range channels {
			for k := range convWidth {
				out[k*channels+i] = row[i*convWidth+k]
			}
		}
	}
	return conv{ordered, c.bias}
}

func (m *Model) encode(ctx context.Context, mel []float32, threads int) (*crossMemory, error) {
	size := int(m.shape.AudioState)
	x := m.first.apply(mel, int(m.shape.Mels), 1, threads)
	x = m.second.apply(x, size, 2, threads)
	add(x, m.audioPosition)
	frames := len(x) / size
	normed, out := make([]float32, len(x)), make([]float32, len(x))
	query, key, value := make([]float32, len(x)), make([]float32, len(x)), make([]float32, len(x))
	wide := make([]float32, 4*len(x))
	for i := range m.encoder {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		l := &m.encoder[i]
		l.self.norm.applyAll(normed, x, threads)
		l.self.query.apply(query, normed, threads)
		l.self.key.apply(key, normed, threads)
		l.self.value.apply(value, normed, threads)
		attendAll(out, query, byHead(key, size, int(m.shape.AudioHeads)), byHead(value, size, int(m.shape.AudioHeads)), size, int(m.shape.AudioHeads), threads)
		l.self.last.apply(normed, out, threads)
		add(x, normed)
		l.feedForward(x, normed, wide, threads)
	}
	m.encoderNorm.applyAll(normed, x, threads)
	memory := &crossMemory{}
	heads := int(m.shape.TextHeads)
	for i := range m.decoder {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		cross := &m.decoder[i].cross
		cross.key.apply(key, normed, threads)
		cross.value.apply(value, normed, threads)
		memory.keys = append(memory.keys, byHead(key[:frames*size], size, heads))
		memory.values = append(memory.values, byHead(value[:frames*size], size, heads))
	}
	return memory, nil
}

func (l *layer) feedForward(x, normed, wide []float32, threads int) {
	l.norm.applyAll(normed, x, threads)
	l.up.apply(wide, normed, threads)
	parallel(threads, len(wide)/blockSize, func(first, last int) { gelu(wide[first*blockSize : last*blockSize]) })
	l.down.apply(normed, wide, threads)
	add(x, normed)
}

func (n norm) applyAll(dst, src []float32, threads int) {
	size := len(n.weight)
	parallel(threads, len(src)/size, func(first, last int) { n.apply(dst[first*size:last*size], src[first*size:last*size]) })
}

func byHead(values []float32, size, heads int) []float32 {
	width, count := size/heads, len(values)/size
	out := make([]float32, len(values))
	for h := range heads {
		for i := range count {
			copy(out[(h*count+i)*width:][:width], values[i*size+h*width:])
		}
	}
	return out
}

func attendAll(dst, query, keys, values []float32, size, heads, threads int) {
	width, count, vectors := size/heads, len(keys)/size, len(query)/size
	scale := float32(1 / math.Sqrt(float64(width)))
	tiles := (vectors + rowTile - 1) / rowTile
	parallel(threads, heads*tiles, func(first, last int) {
		weights := make([]float32, rowTile*count)
		queries := make([]float32, rowTile*width)
		for job := first; job < last; job++ {
			head, tile := job/tiles, job%tiles
			start := tile * rowTile
			rows := min(rowTile, vectors-start)
			for i := range rows {
				for j, q := range query[(start+i)*size+head*width:][:width] {
					queries[i*width+j] = q * scale
				}
			}
			mulFloat(weights[:rows*count], keys[head*count*width:][:count*width], queries[:rows*width], width)
			for i := range rows {
				row := weights[i*count:][:count]
				softmax(row)
				out := dst[(start+i)*size+head*width:][:width]
				clear(out)
				addWeighted(out, values[head*count*width:][:count*width], row)
			}
		}
	})
}
