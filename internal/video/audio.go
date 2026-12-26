package video

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/gen2brain/aac"
	"github.com/pion/opus"
)

const (
	loudnessStep  = 100 * time.Millisecond
	peakFloor     = 0.01
	peakRise      = 1.6
	peakSpacing   = 500 * time.Millisecond
	opusRate      = 48000
	opusPreSkip   = 312
	maxOpusFrames = 5760
	audioRunUp    = 200 * time.Millisecond
	endless       = time.Duration(math.MaxInt64)
)

type moment struct {
	at    time.Duration
	score float64
}

func audioPeaks(ctx context.Context, src *source) (peaks []moment, err error) {
	if src.audio == nil {
		return nil, nil
	}
	defer recoverDecoder(&err)
	meter := &loudness{}
	err = decodeAudio(ctx, src, span{end: endless}, meter.add)
	return findPeaks(meter.levels()), err
}

type soundSink func(at time.Duration, pcm []float32, channels, rate int)

func decodeAudio(ctx context.Context, src *source, part span, sink soundSink) error {
	switch src.info.Audio {
	case codecAAC:
		return decodeAAC(ctx, src.audio, src.audioConfig, part, sink)
	case codecOpus:
		return decodeOpus(ctx, src.audio, part, sink)
	}
	return fmt.Errorf("%w audio codec", ErrUnsupported)
}

type loudness struct {
	sums   []float64
	counts []int
}

func (l *loudness) add(at time.Duration, pcm []float32, channels, rate int) {
	if channels <= 0 || rate <= 0 {
		return
	}
	for i := 0; i+channels <= len(pcm); i += channels {
		when := at + time.Duration(i/channels)*time.Second/time.Duration(rate)
		if when < 0 {
			continue
		}
		slot := int(when / loudnessStep)
		for len(l.sums) <= slot {
			l.sums, l.counts = append(l.sums, 0), append(l.counts, 0)
		}
		for _, value := range pcm[i : i+channels] {
			l.sums[slot] += float64(value) * float64(value)
		}
		l.counts[slot] += channels
	}
}

func (l *loudness) levels() []float64 {
	levels := make([]float64, len(l.sums))
	for i, sum := range l.sums {
		if l.counts[i] > 0 {
			levels[i] = math.Sqrt(sum / float64(l.counts[i]))
		}
	}
	return levels
}

func decodeAAC(ctx context.Context, track samples, fallback []byte, part span, sink soundSink) error {
	var decoder *aac.Decoder
	var pcm []float32
	for i := range track.Len() {
		if err := ctx.Err(); err != nil {
			return err
		}
		at, _ := track.SampleTime(i)
		if !part.audible(at) {
			continue
		}
		data, raw, err := track.SampleData(i, nil)
		if err != nil {
			return err
		}
		if decoder == nil {
			if len(raw) == 0 {
				raw = fallback
			}
			config, err := aac.ParseConfig(audioSpecificConfig(raw))
			if err != nil {
				return err
			}
			if decoder, err = aac.NewDecoder(config); err != nil {
				return err
			}
		}
		if pcm, err = decoder.Decode(pcm[:0], data); err != nil {
			return err
		}
		config := decoder.Config()
		rate := config.SampleRate
		if config.SBR && config.ExtSampleRate > 0 {
			rate = config.ExtSampleRate
		}
		sink(at, pcm, config.Channels, rate)
	}
	return nil
}

func decodeOpus(ctx context.Context, track samples, part span, sink soundSink) error {
	decoder, err := opus.NewDecoderWithOutput(opusRate, 2)
	if err != nil {
		return err
	}
	pcm := make([]float32, maxOpusFrames*2)
	delay := time.Duration(opusPreSkip) * time.Second / opusRate
	for i := range track.Len() {
		if err := ctx.Err(); err != nil {
			return err
		}
		at, _ := track.SampleTime(i)
		if !part.audible(at) {
			continue
		}
		data, _, err := track.SampleData(i, nil)
		if err != nil {
			return err
		}
		n, err := decoder.DecodeToFloat32(data, pcm)
		if err != nil {
			return err
		}
		sink(at-delay, pcm[:n*2], 2, opusRate)
	}
	return nil
}

func (s span) audible(at time.Duration) bool { return at >= s.start-audioRunUp && at < s.end }

func audioSpecificConfig(raw []byte) []byte {
	if len(raw) < 5 || raw[0] != 0 {
		return raw
	}
	rest := raw[4:]
	for len(rest) > 0 {
		tag, body := descriptor(rest)
		switch tag {
		case 3:
			skip := 3
			if len(body) > 2 {
				if body[2]&0x80 != 0 {
					skip += 2
				}
				if body[2]&0x40 != 0 && len(body) > skip {
					skip += 1 + int(body[skip])
				}
				if body[2]&0x20 != 0 {
					skip += 2
				}
			}
			if len(body) < skip {
				return raw
			}
			rest = body[skip:]
		case 4:
			if len(body) < 13 {
				return raw
			}
			rest = body[13:]
		case 5:
			return body
		default:
			return raw
		}
	}
	return raw
}

func descriptor(data []byte) (tag byte, body []byte) {
	length := 0
	for i := 1; i < len(data) && i < 5; i++ {
		length = length<<7 | int(data[i]&0x7f)
		if data[i]&0x80 == 0 {
			if length > len(data)-i-1 {
				return 0, nil
			}
			return data[0], data[i+1 : i+1+length]
		}
	}
	return 0, nil
}

func findPeaks(levels []float64) []moment {
	const window = 10
	var found []moment
	for i, level := range levels {
		if level < peakFloor {
			continue
		}
		start := max(0, i-window)
		before := peakFloor
		if i > start {
			sum := 0.0
			for _, value := range levels[start:i] {
				sum += value
			}
			before = max(peakFloor, sum/float64(i-start))
		}
		if rise := level / before; rise >= peakRise {
			found = append(found, moment{at: time.Duration(i) * loudnessStep, score: rise * math.Sqrt(level)})
		}
	}
	return strongest(found, peakSpacing)
}

func strongest(found []moment, spacing time.Duration) []moment {
	slices.SortStableFunc(found, func(a, b moment) int { return cmp.Compare(b.score, a.score) })
	var kept []moment
	for _, candidate := range found {
		if !slices.ContainsFunc(kept, func(other moment) bool { return (candidate.at - other.at).Abs() < spacing }) {
			kept = append(kept, candidate)
		}
		if len(kept) == maxFrames {
			break
		}
	}
	return kept
}
