package whisper

import (
	"math"
	"sync"
	"sync/atomic"
)

const (
	normEpsilon  = 1e-5
	geluLimit    = 8
	geluSteps    = 512
	expSteps     = 64
	expFloor     = -20
	dotRows      = 4
	parallelPart = 4
	vectorWidth  = 8
	headWidth    = 64
)

var quantizedPool = sync.Pool{New: func() any { return new(quantized) }}

var geluTable = func() []float32 {
	table := make([]float32, 2*geluLimit*geluSteps+2)
	for i := range table {
		x := float64(i)/geluSteps - geluLimit
		table[i] = float32(0.5 * x * (1 + math.Tanh(math.Sqrt(2/math.Pi)*x*(1+0.044715*x*x))))
	}
	return table
}()

var expTable = func() (table [expSteps]uint32) {
	for i := range table {
		table[i] = math.Float32bits(float32(math.Exp2(-float64(i) / expSteps)))
	}
	return table
}()

func parallel(threads, count int, work func(first, last int)) {
	threads = min(threads, count)
	if threads <= 1 {
		work(0, count)
		return
	}
	size := max(1, count/(threads*parallelPart))
	var next atomic.Int64
	loop := func() {
		for {
			first := int(next.Add(int64(size))) - size
			if first >= count {
				return
			}
			work(first, min(first+size, count))
		}
	}
	var group sync.WaitGroup
	for range threads - 1 {
		group.Go(loop)
	}
	loop()
	group.Wait()
}

func grow[T any](buffer []T, size int) []T {
	if cap(buffer) < size {
		return make([]T, size)
	}
	return buffer[:size]
}

func add(dst, src []float32) {
	src = src[:len(dst)]
	for i := range dst {
		dst[i] += src[i]
	}
}

func addEach(dst, bias []float32) {
	for start := 0; start < len(dst); start += len(bias) {
		add(dst[start:start+len(bias)], bias)
	}
}

func gelu(values []float32) {
	for i, x := range values {
		if x >= geluLimit {
			continue
		}
		if !(x > -geluLimit) {
			values[i] = 0
			continue
		}
		position := (x + geluLimit) * geluSteps
		index := int(position)
		low, high := geluTable[index], geluTable[index+1]
		values[i] = low + (high-low)*(position-float32(index))
	}
}

func (n norm) apply(dst, src []float32) {
	size := len(n.weight)
	for start := 0; start < len(src); start += size {
		in, out := src[start:start+size], dst[start:start+size]
		var sum, squares float64
		for _, x := range in {
			sum += float64(x)
		}
		mean := float32(sum / float64(size))
		for i, x := range in {
			x -= mean
			out[i] = x
			squares += float64(x * x)
		}
		scale := float32(1 / math.Sqrt(squares/float64(size)+normEpsilon))
		weight, bias := n.weight[:len(out)], n.bias[:len(out)]
		for i := range out {
			out[i] = out[i]*scale*weight[i] + bias[i]
		}
	}
}

func softmax(values []float32) {
	whole := 0
	if vectors {
		whole = len(values) &^ (vectorWidth - 1)
	}
	if whole == 0 {
		softmaxPlain(values)
		return
	}
	peak := peakOf(&values[0], whole)
	for _, x := range values[whole:] {
		peak = max(peak, x)
	}
	sum := expSum(&values[0], whole, peak) + expPlain(values[whole:], peak)
	scale := 1 / sum
	for i := range values {
		values[i] *= scale
	}
}

func softmaxPlain(values []float32) {
	peak := float32(math.Inf(-1))
	for _, x := range values {
		peak = max(peak, x)
	}
	scale := 1 / expPlain(values, peak)
	for i := range values {
		values[i] *= scale
	}
}

func expPlain(values []float32, peak float32) (sum float32) {
	for i, x := range values {
		x -= peak
		if !(x > expFloor) {
			values[i] = 0
			continue
		}
		step := uint32(-x*(expSteps/math.Ln2) + 0.5)
		rest := x + float32(step)*(math.Ln2/expSteps)
		base := math.Float32frombits(expTable[step%expSteps] - step/expSteps<<23)
		x = base + base*(rest+rest*rest*0.5)
		values[i] = x
		sum += x
	}
	return sum
}

func mulFloat(dst, rows, vectors []float32, size int) {
	count := len(rows) / size
	pairs := len(vectors) / size / 2
	for r := 0; r+dotRows <= count; r += dotRows {
		four := rows[r*size:][:dotRows*size]
		for p := range pairs {
			a, b := vectors[2*p*size:][:size], vectors[(2*p+1)*size:][:size]
			x, y := dotFour(four, a, b)
			copy(dst[2*p*count+r:], x[:])
			copy(dst[(2*p+1)*count+r:], y[:])
		}
		if len(vectors)/size%2 == 1 {
			last := vectors[2*pairs*size:][:size]
			x, _ := dotFour(four, last, last)
			copy(dst[2*pairs*count+r:], x[:])
		}
	}
	for r := count / dotRows * dotRows; r < count; r++ {
		row := rows[r*size:][:size]
		for v := range len(vectors) / size {
			dst[v*count+r] = dot(row, vectors[v*size:][:size])
		}
	}
}

func dotFour(four, a, b []float32) (x, y [dotRows]float32) {
	size := len(a)
	whole := 0
	if vectors {
		whole = size &^ (vectorWidth - 1)
	}
	if whole > 0 {
		dotFloats(&four[0], &a[0], &b[0], size, whole, &x, &y)
		if whole == size {
			return x, y
		}
	}
	u, v := dotFourPlain(four[whole:size], four[size+whole:2*size], four[2*size+whole:3*size], four[3*size+whole:4*size], a[whole:], b[whole:])
	for i := range dotRows {
		x[i] += u[i]
		y[i] += v[i]
	}
	return x, y
}

func dotFourPlain(r0, r1, r2, r3, a, b []float32) (x, y [dotRows]float32) {
	size := len(a)
	r0, r1, r2, r3, b = r0[:size], r1[:size], r2[:size], r3[:size], b[:size]
	var x0, x1, x2, x3, y0, y1, y2, y3 float32
	for i, u := range a {
		v := b[i]
		w := r0[i]
		x0 += w * u
		y0 += w * v
		w = r1[i]
		x1 += w * u
		y1 += w * v
		w = r2[i]
		x2 += w * u
		y2 += w * v
		w = r3[i]
		x3 += w * u
		y3 += w * v
	}
	return [dotRows]float32{x0, x1, x2, x3}, [dotRows]float32{y0, y1, y2, y3}
}

func dot(a, b []float32) (sum float32) {
	b = b[:len(a)]
	for i, x := range a {
		sum += x * b[i]
	}
	return sum
}

func addWeighted(dst, rows, weights []float32) {
	size := len(dst)
	if vectors && size == headWidth {
		sumHeads(&dst[0], &rows[0], &weights[0], len(weights))
		return
	}
	var picked [dotRows]int
	count := 0
	flush := func() {
		a, b := rows[picked[0]*size:][:size], rows[picked[1]*size:][:size]
		c, d := rows[picked[2]*size:][:size], rows[picked[3]*size:][:size]
		wa, wb, wc, wd := weights[picked[0]], weights[picked[1]], weights[picked[2]], weights[picked[3]]
		for i := range dst {
			dst[i] += wa*a[i] + wb*b[i] + wc*c[i] + wd*d[i]
		}
		count = 0
	}
	for i, weight := range weights {
		if weight < weightFloor {
			continue
		}
		picked[count] = i
		if count++; count == dotRows {
			flush()
		}
	}
	for _, i := range picked[:count] {
		row, weight := rows[i*size:][:size], weights[i]
		for j := range dst {
			dst[j] += weight * row[j]
		}
	}
}

const weightFloor = 1e-6
