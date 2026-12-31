package whisper

import (
	"math"
	"math/cmplx"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/neural"
)

const (
	SampleRate   = 16000
	fftSize      = 400
	hopSize      = 160
	frameRate    = SampleRate / hopSize
	windowFrames = 30 * frameRate
	melRange     = 8
	melFloor     = 1e-10
)

type spectrogram struct {
	mels   int
	frames int
	data   []float32
	empty  float32
}

type transform struct {
	window [fftSize]float64
	turns  [fftSize]complex128
}

var fourier = func() *transform {
	t := &transform{}
	for i := range fftSize {
		angle := 2 * math.Pi * float64(i) / fftSize
		t.window[i] = 0.5 * (1 - math.Cos(angle))
		t.turns[i] = cmplx.Rect(1, -angle)
	}
	return t
}()

func (t *transform) run(out, in, scratch []complex128, stride int) {
	size := len(out)
	if size%2 == 1 {
		for k := range out {
			var sum complex128
			for n := range size {
				sum += in[n*stride] * t.turns[k*n%size*(fftSize/size)]
			}
			out[k] = sum
		}
		return
	}
	half := size / 2
	even, odd := scratch[:half], scratch[half:size]
	t.run(even, in, out, stride*2)
	t.run(odd, in[stride:], out, stride*2)
	for k := range half {
		turned := odd[k] * t.turns[k*(fftSize/size)]
		out[k], out[k+half] = even[k]+turned, even[k]-turned
	}
}

func newSpectrogram(samples, filters []float32, mels, threads int) *spectrogram {
	s := &spectrogram{mels: mels, frames: 1 + max(0, len(samples)-fftSize/2)/hopSize}
	s.data = make([]float32, s.frames*mels)
	spans := filterSpans(filters, mels)
	neural.Parallel(threads, s.frames, func(first, last int) {
		in, out, scratch := make([]complex128, fftSize), make([]complex128, fftSize), make([]complex128, fftSize)
		var power [spectrumBins]float64
		for frame := first; frame < last; frame++ {
			for i := range in {
				at := frame*hopSize + i - fftSize/2
				if at < 0 {
					at = -at
				}
				in[i] = 0
				if at < len(samples) {
					in[i] = complex(float64(samples[at])*fourier.window[i], 0)
				}
			}
			fourier.run(out, in, scratch, 1)
			for i := range power {
				power[i] = real(out[i])*real(out[i]) + imag(out[i])*imag(out[i])
			}
			for m := range mels {
				sum := 0.0
				for i := spans[m][0]; i < spans[m][1]; i++ {
					sum += power[i] * float64(filters[m*spectrumBins+i])
				}
				s.data[frame*mels+m] = float32(math.Log10(max(sum, melFloor)))
			}
		}
	})
	peak := float32(math.Inf(-1))
	for _, value := range s.data {
		peak = max(peak, value)
	}
	floor := peak - melRange
	for i, value := range s.data {
		s.data[i] = (max(value, floor) + 4) / 4
	}
	s.empty = (max(float32(math.Log10(melFloor)), floor) + 4) / 4
	return s
}

func filterSpans(filters []float32, mels int) [][2]int {
	spans := make([][2]int, mels)
	for m := range mels {
		first, last := spectrumBins, 0
		for i, weight := range filters[m*spectrumBins:][:spectrumBins] {
			if weight != 0 {
				first, last = min(first, i), i+1
			}
		}
		spans[m] = [2]int{first, last}
	}
	return spans
}

func (s *spectrogram) window(start int) []float32 {
	out := make([]float32, windowFrames*s.mels)
	copied := 0
	if start < s.frames {
		copied = copy(out, s.data[start*s.mels:])
	}
	for i := copied; i < len(out); i++ {
		out[i] = s.empty
	}
	return out
}
