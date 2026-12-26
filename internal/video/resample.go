package video

import (
	"math"
	"time"
)

const (
	filterCrossings = 16
	filterCutoff    = 0.95
	largestGap      = 50 * time.Millisecond
	compactAfter    = 1 << 16
)

type resampler struct {
	target  int
	start   time.Duration
	end     time.Duration
	rate    int
	up      int
	down    int
	filters [][]float32
	input   []float32
	origin  int
	total   int
	output  []float32
}

func newResampler(target int, part span) *resampler {
	return &resampler{target: target, start: part.start, end: part.end}
}

func (r *resampler) limit() int {
	return int((r.end - r.start).Seconds() * float64(r.target))
}

func (r *resampler) add(at time.Duration, pcm []float32, channels, rate int) {
	if channels <= 0 || rate <= 0 || len(pcm) < channels {
		return
	}
	if r.rate == 0 {
		r.setRate(rate)
	}
	if rate != r.rate {
		return
	}
	expected := time.Duration(float64(r.total) / float64(rate) * float64(time.Second))
	switch gap := at - r.start - expected; {
	case gap > largestGap || (r.total == 0 && gap > 0):
		silence := int(gap.Seconds() * float64(rate))
		if most := int((r.end-r.start).Seconds()*float64(rate)) - r.total; silence > most {
			return
		}
		r.input = append(r.input, make([]float32, silence)...)
		r.total += silence
	case r.total == 0 && gap < 0:
		pcm = pcm[min(len(pcm), int(-gap.Seconds()*float64(rate))*channels):]
	}
	scale := 1 / float32(channels)
	for i := 0; i+channels <= len(pcm); i += channels {
		var sum float32
		for _, value := range pcm[i : i+channels] {
			sum += value
		}
		r.input = append(r.input, sum*scale)
		r.total++
	}
	r.drain(r.total)
}

func (r *resampler) setRate(rate int) {
	divisor := rate
	for rest := r.target; rest != 0; {
		divisor, rest = rest, divisor%rest
	}
	r.rate, r.up, r.down = rate, r.target/divisor, rate/divisor
	cutoff := filterCutoff * math.Min(1, float64(r.target)/float64(rate))
	half := int(math.Ceil(filterCrossings / cutoff))
	r.filters = make([][]float32, r.up)
	for phase := range r.filters {
		filter := make([]float32, 2*half)
		sum := 0.0
		for i := range filter {
			x := float64(i-half+1) - float64(phase)/float64(r.up)
			value := cutoff
			if x != 0 {
				value = math.Sin(math.Pi*cutoff*x) / (math.Pi * x)
			}
			value *= 0.5 + 0.5*math.Cos(math.Pi*min(1, math.Abs(x)/float64(half)))
			filter[i] = float32(value)
			sum += value
		}
		for i := range filter {
			filter[i] /= float32(sum)
		}
		r.filters[phase] = filter
	}
}

func (r *resampler) drain(available int) {
	half := len(r.filters[0]) / 2
	limit := r.limit()
	for len(r.output) < limit {
		position := len(r.output) * r.down
		center := position / r.up
		if center+half >= available {
			break
		}
		first := center - half + 1 - r.origin
		var sum float32
		for i, weight := range r.filters[position%r.up] {
			if at := first + i; at >= 0 && at < len(r.input) {
				sum += weight * r.input[at]
			}
		}
		r.output = append(r.output, sum)
	}
	if used := len(r.output)*r.down/r.up - half - r.origin; used > compactAfter {
		used = min(used, len(r.input))
		r.input = r.input[:copy(r.input, r.input[used:])]
		r.origin += used
	}
}

func (r *resampler) finish() []float32 {
	if r.rate > 0 {
		r.drain(r.total + len(r.filters[0]))
	}
	return r.output
}
