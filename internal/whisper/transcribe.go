package whisper

import (
	"context"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/neural"
)

const (
	shortestPart  = 10
	lastPart      = 500
	historyLimit  = 0.5
	quietFloor    = 0.0005
	quietShare    = 0.01
	quietStep     = frameRate / 10
	quietRun      = 2 * frameRate
	quietLead     = frameRate / 5
	frameDuration = time.Second / frameRate
)

type Segment struct {
	Start, End time.Duration
	Text       string
}

type Result struct {
	Language string
	Segments []Segment
}

type session struct {
	model    *Model
	mel      *spectrogram
	threads  int
	frames   int
	language int
	past     []int
	segments []Segment
}

type attempt struct {
	sequence *sequence
	prompt   []int
	noSpeech float64
}

func (m *Model) Transcribe(ctx context.Context, samples []float32, threads int) (Result, error) {
	loud := loudSteps(samples)
	if !slices.Contains(loud, true) {
		return Result{}, nil
	}
	s := &session{model: m, threads: max(1, threads), language: -1}
	s.mel = newSpectrogram(samples, m.filters, int(m.shape.Mels), s.threads)
	s.frames = s.mel.frames
	for seek := skipQuiet(loud, 0); seek+shortestPart < s.frames; seek = skipQuiet(loud, seek) {
		delta, err := s.window(ctx, seek)
		if err != nil {
			return Result{}, err
		}
		seek += max(delta, shortestPart)
	}
	result := Result{Segments: s.segments}
	if s.language >= 0 {
		result.Language = languages[s.language]
	}
	return result, nil
}

func loudSteps(samples []float32) []bool {
	const size = quietStep * hopSize
	levels := make([]float64, (len(samples)+size-1)/size)
	peak := 0.0
	for i := range levels {
		part := samples[i*size : min((i+1)*size, len(samples))]
		for _, x := range part {
			levels[i] += float64(x * x)
		}
		levels[i] = math.Sqrt(levels[i] / float64(len(part)))
		peak = max(peak, levels[i])
	}
	loud := make([]bool, len(levels))
	for i, level := range levels {
		loud[i] = level > max(quietFloor, peak*quietShare)
	}
	return loud
}

func skipQuiet(loud []bool, seek int) int {
	at := seek / quietStep
	next := at
	for next < len(loud) && !loud[next] {
		next++
	}
	if next == len(loud) {
		return len(loud)*quietStep + windowFrames
	}
	if (next-at)*quietStep < quietRun {
		return seek
	}
	return next*quietStep - quietLead
}

func (s *session) window(ctx context.Context, seek int) (int, error) {
	audio, err := s.model.encode(ctx, s.mel.window(seek), s.threads)
	if err != nil {
		return 0, err
	}
	if s.language < 0 {
		if s.language, err = s.detect(ctx, audio); err != nil {
			return 0, err
		}
	}
	if seek+lastPart >= s.frames {
		s.past = nil
	}
	var best attempt
	for i := 0; i <= attempts; i++ {
		temperature := float32(i) * temperatureStep
		if best, err = s.try(ctx, audio, temperature, s.frames-seek); err != nil {
			return 0, err
		}
		if !best.sequence.failed && (best.sequence.average() >= logProbLimit || best.noSpeech >= noSpeechLimit) {
			break
		}
	}
	return s.keep(best, seek), nil
}

func (s *session) detect(ctx context.Context, audio *crossMemory) (int, error) {
	t := s.model.tokens
	logits, err := s.model.decode(ctx, []step{{token: t.start, memory: s.model.newTextMemory()}}, audio, true, s.threads)
	if err != nil {
		return 0, err
	}
	best := 0
	for i := range min(t.languages, len(languages)) {
		if logits[t.start+1+i] > logits[t.start+1+best] {
			best = i
		}
	}
	return best, nil
}

func (s *session) prompt(temperature float32) []int {
	t := s.model.tokens
	var prompt []int
	if len(s.past) > 0 && temperature < historyLimit {
		prompt = append(prompt, t.previous)
		prompt = append(prompt, s.past[max(0, len(s.past)-int(s.model.shape.TextContext)/2+1):]...)
	}
	return append(prompt, t.start, t.start+1+s.language, t.transcribe)
}

func (s *session) try(ctx context.Context, audio *crossMemory, temperature float32, remaining int) (attempt, error) {
	m := s.model
	prompt := s.prompt(temperature)
	first := &sequence{delta: windowFrames, memory: m.newTextMemory(), random: rand.New(rand.NewPCG(0, 0))}
	steps := make([]step, len(prompt))
	for i, token := range prompt {
		steps[i] = step{token, i, first.memory}
	}
	logits, err := m.decode(ctx, steps, audio, true, s.threads)
	if err != nil {
		return attempt{}, err
	}
	result := attempt{prompt: prompt, noSpeech: noSpeech(logits, m.tokens.noSpeech)}
	m.tokens.filter(first, logits, temperature)
	sequences := []*sequence{first}
	if temperature > 0 {
		for i := 1; i < attempts; i++ {
			other := &sequence{delta: windowFrames, memory: m.newTextMemory(), random: rand.New(rand.NewPCG(0, uint64(i)))}
			other.memory.copyFrom(first.memory, len(prompt)*int(m.shape.TextState))
			other.scores = slices.Clone(first.scores)
			sequences = append(sequences, other)
		}
	}
	if err := s.run(ctx, sequences, audio, len(prompt), temperature, remaining); err != nil {
		return attempt{}, err
	}
	score := math.Inf(-1)
	result.sequence = first
	for _, candidate := range sequences {
		if candidate.failed || candidate.repeats() {
			candidate.failed = true
			continue
		}
		if average := candidate.average(); average > score {
			score, result.sequence = average, candidate
		}
	}
	return result, nil
}

func (s *session) run(ctx context.Context, sequences []*sequence, audio *crossMemory, past int, temperature float32, remaining int) error {
	m := s.model
	limit := int(m.shape.TextContext)/2 - 4
	for i := range limit {
		var steps []step
		var active []*sequence
		for _, sequence := range sequences {
			if !sequence.open() {
				continue
			}
			sequence.pick(temperature)
			if sequence.advance(m.tokens, i, limit, remaining); sequence.open() {
				active = append(active, sequence)
				steps = append(steps, step{sequence.tokens[i], past + i, sequence.memory})
			}
		}
		if len(active) == 0 || i == limit-1 {
			return nil
		}
		logits, err := m.decode(ctx, steps, audio, false, s.threads)
		if err != nil {
			return err
		}
		vocab := len(logits) / len(active)
		neural.Parallel(s.threads, len(active), func(first, last int) {
			for j := first; j < last; j++ {
				m.tokens.filter(active[j], logits[j*vocab:][:vocab], temperature)
			}
		})
	}
	return nil
}

func (s *session) keep(best attempt, seek int) int {
	t := s.model.tokens
	tokens := best.sequence.tokens[:best.sequence.kept]
	silent := best.noSpeech > noSpeechLimit && best.sequence.average() < logProbLimit
	s.past = nil
	if best.prompt[0] == t.previous {
		s.past = slices.Clone(best.prompt[1 : len(best.prompt)-3])
	}
	delta := best.sequence.delta
	if !silent {
		s.past = append(s.past, tokens...)
		s.collect(tokens, seek, delta)
	}
	if n := len(tokens); n > 1 && tokens[n-2] < t.time && tokens[n-1] > t.time {
		return min(s.frames-seek, windowFrames)
	}
	return delta
}

func (s *session) collect(tokens []int, seek, delta int) {
	t := s.model.tokens
	start := seek
	var text strings.Builder
	flush := func(end int) {
		if words := strings.TrimSpace(strings.ToValidUTF8(text.String(), "")); words != "" {
			end = min(end, s.frames)
			s.segments = append(s.segments, Segment{Start: time.Duration(start) * frameDuration, End: time.Duration(end) * frameDuration, Text: words})
		}
		text.Reset()
	}
	for _, token := range tokens {
		switch {
		case token >= t.time:
			at := seek + framesPerTime*(token-t.time)
			flush(at)
			start = at
		case token < min(t.end, len(s.model.words)):
			text.WriteString(s.model.words[token])
		}
	}
	flush(seek + delta)
}
