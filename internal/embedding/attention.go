package embedding

import (
	"math"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/neural"
)

type rotation struct{ cos, sin []float32 }

func newRotation(count, width int, base float64) rotation {
	half := width / 2
	r := rotation{make([]float32, count*half), make([]float32, count*half)}
	for i := range half {
		speed := math.Pow(base, -float64(2*i)/float64(width))
		for at := range count {
			sin, cos := math.Sincos(float64(at) * speed)
			r.sin[at*half+i], r.cos[at*half+i] = float32(sin), float32(cos)
		}
	}
	return r
}

func (r rotation) apply(values []float32, at int) {
	half := len(values) / 2
	low, high := values[:half], values[half:]
	cos, sin := r.cos[at*half:][:half], r.sin[at*half:][:half]
	for i, x := range low {
		y := high[i]
		low[i], high[i] = x*cos[i]-y*sin[i], y*cos[i]+x*sin[i]
	}
}

func byHead(values []float32, width, heads int) []float32 {
	count := len(values) / width / heads
	out := make([]float32, len(values))
	for h := range heads {
		for i := range count {
			copy(out[(h*count+i)*width:][:width], values[(i*heads+h)*width:])
		}
	}
	return out
}

func byColumn(values []float32, width int) []float32 {
	count := len(values) / width
	out := make([]float32, len(values))
	for i := range count {
		for j, value := range values[i*width:][:width] {
			out[j*count+i] = value
		}
	}
	return out
}

func (a *attention) attend(dst, src []float32, size, heads, threads int) {
	count, width := len(src)/size, a.width
	project := func(matrix *neural.Packed, heads int, norm []float32, turn *rotation) []float32 {
		out := make([]float32, count*matrix.Rows)
		matrix.Mul(out, src, threads)
		out = byHead(out, width, heads)
		neural.Parallel(threads, heads*count, func(first, last int) {
			normalize(out[first*width:last*width], out[first*width:last*width], norm)
			for i := first; turn != nil && i < last; i++ {
				turn.apply(out[i*width:][:width], i%count)
			}
		})
		return out
	}
	turn := newRotation(count, width, a.base)
	plain := make([]float32, width)
	for i := range plain {
		plain[i] = 1
	}
	queries, keys := project(a.query, heads, a.queryNorm, &turn), project(a.key, a.keyHeads, a.keyNorm, &turn)
	values := project(a.value, a.keyHeads, plain, nil)
	columns := make([][]float32, a.keyHeads)
	neural.Parallel(threads, a.keyHeads, func(first, last int) {
		for h := first; h < last; h++ {
			columns[h] = byColumn(values[h*count*width:][:count*width], width)
		}
	})
	joined, tiles := make([]float32, count*heads*width), (count+rowTile-1)/rowTile
	neural.Parallel(threads, heads*tiles, func(first, last int) {
		weights, out := make([]float32, rowTile*count), make([]float32, rowTile*width)
		for job := first; job < last; job++ {
			head, start := job/tiles, job%tiles*rowTile
			shared, rows := head*a.keyHeads/heads, min(rowTile, count-start)
			neural.MulFloat(weights[:rows*count], keys[shared*count*width:][:count*width], queries[(head*count+start)*width:][:rows*width], width)
			for i := range rows {
				row := weights[i*count:][:count]
				from, to := max(0, start+i-a.reach), min(count, start+i+a.reach+1)
				clear(row[:from])
				clear(row[to:])
				neural.Softmax(row[from:to])
			}
			neural.MulFloat(out[:rows*width], columns[shared], weights[:rows*count], count)
			for i := range rows {
				copy(joined[((start+i)*heads+head)*width:][:width], out[i*width:])
			}
		}
	})
	a.last.Mul(dst, joined, threads)
}
