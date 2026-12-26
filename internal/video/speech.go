package video

import (
	"context"
	"fmt"
	"io"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/speech"
)

func ServeSpeech(input io.Reader, output io.Writer) error {
	return speech.Work(input, output, readSpeech)
}

func readSpeech(ctx context.Context, job speech.Job) (samples []float32, err error) {
	defer recoverDecoder(&err)
	src, err := open(job.Path)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	if src.audio == nil {
		return nil, ErrNoAudio
	}
	part := span{start: job.Start, end: job.End}
	sound := newResampler(speech.SampleRate, part)
	if err := decodeAudio(ctx, src, part, sound.add); err != nil {
		return nil, fmt.Errorf("read the audio: %w", err)
	}
	return sound.finish(), nil
}
