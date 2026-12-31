package whisper

import (
	"math"
	"math/rand/v2"
	"slices"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/neural"
)

const (
	firstTimeLimit  = 50
	entropySpan     = 32
	entropyLimit    = 2.4
	logProbLimit    = -1.0
	noSpeechLimit   = 0.6
	temperatureStep = 0.2
	attempts        = 5
	framesPerTime   = 2
)

var impossible = float32(math.Inf(-1))

type sequence struct {
	tokens    []int
	logProbs  []float32
	kept      int
	delta     int
	timed     bool
	failed    bool
	completed bool
	memory    *textMemory
	scores    []float32
	random    *rand.Rand
}

func (s *sequence) open() bool { return !s.failed && !s.completed }

func (s *sequence) average() float64 {
	if s.kept == 0 {
		return math.Inf(-1)
	}
	sum := 0.0
	for _, p := range s.logProbs[:s.kept] {
		sum += float64(p)
	}
	return sum / float64(s.kept)
}

func (s *sequence) entropy() float64 {
	recent := s.tokens[max(0, s.kept-entropySpan):s.kept]
	counts := map[int]int{}
	for _, token := range recent {
		counts[token]++
	}
	total := 0.0
	for _, count := range counts {
		p := float64(count) / float64(len(recent))
		total -= p * math.Log(p)
	}
	return total
}

func (s *sequence) repeats() bool { return s.kept > entropySpan && s.entropy() < entropyLimit }

func (t tokenSet) filter(s *sequence, logits []float32, temperature float32) {
	s.scores = neural.Grow(s.scores, len(logits))
	scores := s.scores
	copy(scores, logits)
	if temperature > 0 {
		for i := range scores {
			scores[i] /= temperature
		}
	}
	ban := func(first, last int) {
		for i := max(0, first); i < min(last, len(scores)); i++ {
			scores[i] = impossible
		}
	}
	initial := len(s.tokens) == 0
	if initial {
		ban(t.end, t.end+1)
		ban(t.space, t.space+1)
		ban(t.time+firstTimeLimit+1, len(scores))
	}
	ban(t.start, t.time)
	if last := len(s.tokens) - 1; last >= 0 && s.tokens[last] >= t.time {
		if last == 0 || s.tokens[last-1] >= t.time {
			ban(t.time, len(scores))
		} else {
			ban(0, t.end)
		}
	}
	if s.timed {
		ban(t.time, t.time+s.delta/framesPerTime)
	}
	logSoftmax(scores)
	times := scores[t.time:]
	peak := slices.Max(times)
	if peak == impossible {
		return
	}
	sum := 0.0
	for _, p := range times {
		if p > impossible {
			sum += math.Exp(float64(p - peak))
		}
	}
	if float32(math.Log(sum))+peak > slices.Max(scores[:t.time]) {
		ban(0, t.time)
	}
}

func logSoftmax(scores []float32) {
	peak := slices.Max(scores)
	sum := 0.0
	for _, x := range scores {
		if x > peak+neural.ExpFloor {
			sum += math.Exp(float64(x - peak))
		}
	}
	total := float32(math.Log(sum)) + peak
	for i := range scores {
		scores[i] -= total
	}
}

func (s *sequence) pick(temperature float32) {
	best := 0
	if temperature == 0 {
		for i, p := range s.scores {
			if p > s.scores[best] {
				best = i
			}
		}
	} else {
		sum := 0.0
		for _, p := range s.scores {
			sum += math.Exp(float64(p))
		}
		left := s.random.Float64() * sum
		for i, p := range s.scores {
			if p == impossible {
				continue
			}
			best = i
			if left -= math.Exp(float64(p)); left <= 0 {
				break
			}
		}
	}
	s.tokens = append(s.tokens, best)
	s.logProbs = append(s.logProbs, s.scores[best])
}

func (s *sequence) advance(t tokenSet, step, steps, remaining int) {
	token := s.tokens[len(s.tokens)-1]
	if token > t.time {
		delta := framesPerTime * (token - t.time)
		if s.timed && s.delta > delta && s.kept < step {
			s.failed = true
			return
		}
		s.delta, s.kept, s.timed = delta, step+1, true
	}
	atEnd := s.delta+shortestPart >= remaining
	if token == t.end || (s.timed && atEnd) {
		if s.kept == 0 {
			if !atEnd {
				s.failed = true
				return
			}
			s.kept = step + 1
		}
		s.completed = true
		return
	}
	if step == steps-1 && (s.kept == 0 || s.delta < windowFrames/2) {
		s.failed = true
	}
}

func noSpeech(logits []float32, token int) float64 {
	peak := slices.Max(logits)
	sum := 0.0
	for _, x := range logits {
		sum += math.Exp(float64(x - peak))
	}
	return math.Exp(float64(logits[token]-peak)) / sum
}
