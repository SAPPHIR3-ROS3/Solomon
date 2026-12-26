package video

import (
	"context"
	"image"
	"math"
	"slices"
	"time"
)

const (
	maxSheets      = 6
	maxFrames      = 54
	maxKeyframes   = 90
	sceneChange    = 0.12
	sceneThumbnail = 48
	shortestGap    = 100 * time.Millisecond
)

type Reason string

const (
	ReasonRegular Reason = "regular"
	ReasonSound   Reason = "sound"
	ReasonScene   Reason = "scene"
)

type pick struct {
	at     time.Duration
	reason Reason
}

type span struct {
	start, end time.Duration
}

func (s span) length() time.Duration { return s.end - s.start }

func (s span) contains(at time.Duration) bool { return at >= s.start && at < s.end }

func sheetBudget(length time.Duration) int {
	switch {
	case length <= 10*time.Second:
		return 1
	case length <= time.Minute:
		return 2
	case length <= 10*time.Minute:
		return 4
	}
	return maxSheets
}

func chooseTimes(part span, budget int, peaks, scenes []moment) []pick {
	base := max(1, budget/2)
	picks := make([]pick, 0, budget)
	for i := range base {
		picks = append(picks, pick{at: part.start + part.length()*time.Duration(i)/time.Duration(base), reason: ReasonRegular})
	}
	spacing := max(shortestGap, part.length()/time.Duration(budget*3))
	add := func(queue []moment, reason Reason) []moment {
		for len(queue) > 0 {
			next := queue[0]
			queue = queue[1:]
			if !part.contains(next.at) {
				continue
			}
			near := slices.IndexFunc(picks, func(p pick) bool { return (p.at - next.at).Abs() < spacing })
			if near < 0 {
				picks = append(picks, pick{at: next.at, reason: reason})
				return queue
			}
			if picks[near].reason == ReasonRegular && near > 0 {
				picks[near] = pick{at: next.at, reason: reason}
				return queue
			}
		}
		return nil
	}
	for len(picks) < budget && len(peaks)+len(scenes) > 0 {
		peaks = add(peaks, ReasonSound)
		if len(picks) < budget {
			scenes = add(scenes, ReasonScene)
		}
	}
	sortPicks(picks)
	for len(picks) < budget {
		widest, gap := -1, 2*shortestGap
		for i, p := range picks {
			end := part.end
			if i+1 < len(picks) {
				end = picks[i+1].at
			}
			if end-p.at > gap {
				widest, gap = i, end-p.at
			}
		}
		if widest < 0 {
			break
		}
		picks = slices.Insert(picks, widest+1, pick{at: picks[widest].at + gap/2, reason: ReasonRegular})
	}
	return picks
}

func sortPicks(picks []pick) {
	slices.SortStableFunc(picks, func(a, b pick) int { return int(min(max(a.at-b.at, -1), 1)) })
}

func sceneChanges(ctx context.Context, src *source, part span) (scenes []moment, err error) {
	defer recoverDecoder(&err)
	keys := keyTimes(src.video, part)
	if len(keys) < 2 {
		return nil, nil
	}
	reader, err := newFrameReader(src)
	if err != nil {
		return nil, err
	}
	var previous *image.RGBA
	for _, at := range keys {
		if ctx.Err() != nil {
			break
		}
		if err := reader.seek(at); err != nil {
			return scenes, err
		}
		current, when, err := reader.next()
		if err != nil {
			return scenes, err
		}
		size := fit(current.luma.width, current.luma.height, sceneThumbnail)
		thumbnail := current.image(size, 0)
		if previous != nil && previous.Rect == thumbnail.Rect {
			if change := difference(previous, thumbnail); change >= sceneChange {
				scenes = append(scenes, moment{at: when, score: change})
			}
		}
		previous = thumbnail
	}
	return strongest(scenes, 0), nil
}

func keyTimes(track samples, part span) []time.Duration {
	var keys []time.Duration
	for i := range track.Len() {
		if at, key := track.SampleTime(i); key && part.contains(at) {
			keys = append(keys, at)
		}
	}
	slices.Sort(keys)
	if len(keys) <= maxKeyframes {
		return keys
	}
	even := make([]time.Duration, maxKeyframes)
	for i := range even {
		even[i] = keys[i*len(keys)/maxKeyframes]
	}
	return even
}

func difference(a, b *image.RGBA) float64 {
	sum := 0.0
	for i := range a.Pix {
		sum += math.Abs(float64(a.Pix[i]) - float64(b.Pix[i]))
	}
	return sum / float64(len(a.Pix)) / 255 * 4 / 3
}
