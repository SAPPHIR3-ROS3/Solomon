package video

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/speech"
)

const (
	transcriptSuffix  = ".speech.json"
	transcriptVersion = 1
	longestTranscript = 30 * time.Minute
	failureMemory     = 10 * time.Minute
)

var (
	ErrNoAudio      = errors.New("the video has no audio")
	errTranscribing = errors.New("the speech is being transcribed")
)

type Transcript struct {
	Version  int              `json:"version"`
	Language string           `json:"language"`
	Segments []speech.Segment `json:"segments"`
	Start    time.Duration    `json:"start"`
	End      time.Duration    `json:"end"`
	Length   time.Duration    `json:"length"`
}

func Transcribe(ctx context.Context, path string, start, end time.Duration) (Transcript, error) {
	if start <= 0 && end <= 0 {
		if job := transcripts.find(path); job != nil {
			select {
			case <-job.done:
				if job.err == nil {
					return job.transcript, nil
				}
			case <-ctx.Done():
				return Transcript{}, ctx.Err()
			}
		}
		if saved, ok := readTranscript(path); ok {
			return saved, nil
		}
	}
	return transcribe(ctx, path, start, end)
}

func transcribe(ctx context.Context, path string, start, end time.Duration) (transcript Transcript, err error) {
	defer recoverDecoder(&err)
	src, err := open(path)
	if err != nil {
		return Transcript{}, err
	}
	defer src.Close()
	if src.audio == nil {
		return Transcript{}, ErrNoAudio
	}
	part, err := selectSpan(src.info.Duration, start, end)
	if err != nil {
		return Transcript{}, err
	}
	part.end = min(part.end, part.start+longestTranscript)
	result, err := speech.Transcribe(ctx, path, part.start, part.end)
	if err != nil {
		return Transcript{}, err
	}
	for i := range result.Segments {
		result.Segments[i].Start += part.start
		result.Segments[i].End += part.start
	}
	return Transcript{Version: transcriptVersion, Language: result.Language, Segments: result.Segments, Start: part.start, End: part.end, Length: src.info.Duration}, nil
}

func (t Transcript) Describe() string {
	var out strings.Builder
	if len(t.Segments) == 0 {
		fmt.Fprintf(&out, "No speech was found from %s to %s.", Clock(t.Start), Clock(t.End))
	} else {
		fmt.Fprintf(&out, "Speech from %s to %s, language %s, transcribed automatically, so words can be wrong:", Clock(t.Start), Clock(t.End), t.Language)
		for _, segment := range t.Segments {
			fmt.Fprintf(&out, "\n%s %s", Clock(segment.Start), segment.Text)
		}
	}
	if t.End < t.Length {
		fmt.Fprintf(&out, "\nThe video lasts %s: transcribeVideo reads the rest from %.0f seconds.", Clock(t.Length), t.End.Seconds())
	}
	return out.String()
}

type transcriptJob struct {
	path       string
	cancel     context.CancelFunc
	done       chan struct{}
	transcript Transcript
	err        error
	ended      time.Time
}

type transcriptJobs struct {
	mu   sync.Mutex
	jobs map[string]*transcriptJob
}

var transcripts = transcriptJobs{jobs: map[string]*transcriptJob{}}

func (t *transcriptJobs) find(path string) *transcriptJob {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.jobs[path]
}

func (t *transcriptJobs) start(path string) *transcriptJob {
	t.mu.Lock()
	defer t.mu.Unlock()
	if job := t.jobs[path]; job != nil {
		select {
		case <-job.done:
			if time.Since(job.ended) < failureMemory {
				return job
			}
		default:
			return job
		}
	}
	if saved, ok := readTranscript(path); ok {
		job := &transcriptJob{done: make(chan struct{}), transcript: saved}
		close(job.done)
		return job
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &transcriptJob{path: path, cancel: cancel, done: make(chan struct{})}
	t.jobs[path] = job
	go t.run(ctx, job)
	return job
}

func (t *transcriptJobs) run(ctx context.Context, job *transcriptJob) {
	defer job.cancel()
	t.mu.Lock()
	defer t.mu.Unlock()
	path := job.path
	var transcript Transcript
	var err error
	for {
		t.mu.Unlock()
		transcript, err = transcribe(ctx, path, 0, 0)
		t.mu.Lock()
		if err == nil || job.path == path || ctx.Err() != nil {
			break
		}
		path = job.path
	}
	path = job.path
	defer close(job.done)
	job.transcript, job.err, job.ended = transcript, err, time.Now()
	if t.jobs[path] != job {
		return
	}
	if err == nil {
		err = writeTranscript(path, transcript)
	}
	if err == nil {
		delete(t.jobs, path)
		return
	}
	if !errors.Is(err, ErrNoAudio) {
		logging.Log(logging.WARNING_LOG_LEVEL, "could not transcribe attached video", logging.LogOptions{Params: map[string]any{"file": filepath.Base(path), "err": err.Error()}})
	}
}

func forgetTranscript(path string) {
	transcripts.mu.Lock()
	defer transcripts.mu.Unlock()
	if job := transcripts.jobs[path]; job != nil {
		job.cancel()
		delete(transcripts.jobs, path)
	}
}

func StartTranscript(path string) {
	transcripts.start(path)
}

func AwaitTranscript(ctx context.Context, path string, waiting func()) error {
	job := transcripts.start(path)
	if _, err := job.result(); !errors.Is(err, errTranscribing) {
		return nil
	}
	if waiting != nil {
		waiting()
	}
	select {
	case <-job.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func DescribeTranscript(path string) string {
	transcript, err := transcripts.start(path).result()
	switch {
	case err == nil:
		return transcript.Describe()
	case errors.Is(err, errTranscribing):
		return "Its speech is still being transcribed: transcribeVideo waits for the text."
	case errors.Is(err, ErrNoAudio):
		return "It has no audio."
	}
	return "Its speech could not be transcribed."
}

func (j *transcriptJob) result() (Transcript, error) {
	select {
	case <-j.done:
		return j.transcript, j.err
	default:
		return Transcript{}, errTranscribing
	}
}

func readTranscript(path string) (Transcript, bool) {
	data, err := os.ReadFile(path + transcriptSuffix)
	if err != nil {
		return Transcript{}, false
	}
	var saved Transcript
	if json.Unmarshal(data, &saved) != nil || saved.Version != transcriptVersion {
		return Transcript{}, false
	}
	return saved, true
}

func writeTranscript(path string, transcript Transcript) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	data, err := json.Marshal(transcript)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path+transcriptSuffix)
}
