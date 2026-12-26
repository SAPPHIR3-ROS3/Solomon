package video

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

const buildTimeout = 90 * time.Second

type Storyboard struct {
	Info   Info
	Start  time.Duration
	End    time.Duration
	Frames []Frame
	Sheets [][]byte
}

func Build(ctx context.Context, path string, start, end time.Duration) (board Storyboard, err error) {
	defer recoverDecoder(&err)
	ctx, cancel := context.WithTimeout(ctx, buildTimeout)
	defer cancel()
	src, err := open(path)
	if err != nil {
		return Storyboard{}, err
	}
	defer src.Close()
	part, err := selectSpan(src.info.Duration, start, end)
	if err != nil {
		return Storyboard{}, err
	}
	board = Storyboard{Info: src.info, Start: part.start, End: part.end}
	peaks, _ := audioPeaks(ctx, src)
	scenes, _ := sceneChanges(ctx, src, part)
	layout := sheetGrid(src.info)
	picks := chooseTimes(part, sheetBudget(part.length())*layout.cells(), peaks, scenes)
	if board.Frames, err = readFrames(ctx, src, picks, layout); err != nil {
		return Storyboard{}, err
	}
	board.Sheets, err = drawSheets(board.Frames, layout)
	return board, err
}

func selectSpan(length, start, end time.Duration) (span, error) {
	length = max(length, time.Millisecond)
	if end <= 0 || end > length {
		end = length
	}
	if start < 0 || start >= end {
		return span{}, fmt.Errorf("the time range is outside the video, which lasts %s", Clock(length))
	}
	return span{start: start, end: end}, nil
}

func readFrames(ctx context.Context, src *source, picks []pick, layout grid) (frames []Frame, err error) {
	reader, err := newFrameReader(src)
	if err != nil {
		return nil, err
	}
	keys := keyTimes(src.video, span{end: src.info.Duration + time.Second})
	size := fit(src.info.Width, src.info.Height, layout.edge)
	position := time.Duration(-1)
	for _, p := range picks {
		if ctx.Err() != nil {
			break
		}
		if position >= p.at {
			continue
		}
		if position < 0 || slices.ContainsFunc(keys, func(key time.Duration) bool { return key > position && key <= p.at }) {
			if err := reader.seek(p.at); err != nil {
				return nil, err
			}
		}
		current, at, err := advance(ctx, reader, p.at)
		if err != nil {
			if len(frames) > 0 || errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		position = at
		frames = append(frames, Frame{At: at, Reason: p.reason, image: current.image(size, src.rotation)})
	}
	if len(frames) == 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("the video has no readable frames in this range")
	}
	return frames, nil
}

func advance(ctx context.Context, reader frameReader, target time.Duration) (frame, time.Duration, error) {
	const tolerance = 5 * time.Millisecond
	for {
		if err := ctx.Err(); err != nil {
			return frame{}, 0, err
		}
		current, at, err := reader.next()
		if err != nil || at+tolerance >= target {
			return current, at, err
		}
	}
}

func (b Storyboard) Describe() string {
	return describe(b.Info, b.Start, b.End, b.Frames, len(b.Sheets))
}

func describe(info Info, start, end time.Duration, frames []Frame, sheets int) string {
	var out strings.Builder
	fmt.Fprintf(&out, "Video of %s, %dx%d, %s", Clock(info.Duration), info.Width, info.Height, info.Codec)
	if info.Audio != "" {
		fmt.Fprintf(&out, " with %s audio", info.Audio)
	}
	fmt.Fprintf(&out, ". %d frames from %s to %s in %d contact sheets, to read left to right and top to bottom; the label on each frame is its time.", len(frames), Clock(start), Clock(end), sheets)
	for _, group := range []struct {
		reason Reason
		text   string
	}{{ReasonSound, "Sudden sounds at"}, {ReasonScene, "Scene changes at"}} {
		var times []string
		for _, f := range frames {
			if f.Reason == group.reason {
				times = append(times, Clock(f.At))
			}
		}
		if len(times) > 0 {
			fmt.Fprintf(&out, " %s %s.", group.text, strings.Join(times, ", "))
		}
	}
	return out.String()
}
