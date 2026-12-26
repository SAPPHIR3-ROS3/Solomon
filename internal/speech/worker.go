package speech

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/whisper"
)

const (
	SampleRate    = whisper.SampleRate
	WorkerCommand = "speech-worker"

	crashNoteBytes = 2048
)

type (
	Segment = whisper.Segment
	Result  = whisper.Result
)

type Job struct {
	Path    string        `json:"path"`
	Start   time.Duration `json:"start"`
	End     time.Duration `json:"end"`
	Model   string        `json:"model"`
	Threads int           `json:"threads"`
	Plain   bool          `json:"plain"`
}

type reply struct {
	Result
	Error string `json:"error,omitempty"`
}

type Reader func(ctx context.Context, job Job) ([]float32, error)

type crashError struct {
	cause error
	note  string
}

func (e *crashError) Error() string { return "the speech worker stopped: " + e.cause.Error() }

var running = make(chan struct{}, 1)

func Transcribe(ctx context.Context, path string, start, end time.Duration) (Result, error) {
	select {
	case running <- struct{}{}:
		defer func() { <-running }()
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	model, err := modelPath(ctx)
	if err != nil {
		return Result{}, err
	}
	job := Job{Path: path, Start: start, End: end, Model: model, Threads: max(1, runtime.GOMAXPROCS(0)/2)}
	result, err := runWorker(ctx, job)
	var crash *crashError
	if errors.As(err, &crash) {
		logging.Log(logging.WARNING_LOG_LEVEL, "speech worker crashed, trying without vector instructions", logging.LogOptions{Params: map[string]any{"err": err.Error(), "stderr": crash.note}})
		job.Plain = true
		return runWorker(ctx, job)
	}
	return result, err
}

func runWorker(ctx context.Context, job Job) (Result, error) {
	path, err := childproc.Self()
	if err != nil {
		return Result{}, err
	}
	command := childproc.CommandContext(ctx, path, WorkerCommand)
	input, err := command.StdinPipe()
	if err != nil {
		return Result{}, err
	}
	defer input.Close()
	var output bytes.Buffer
	note := &headWriter{}
	command.Stdout, command.Stderr = &output, note
	if err := command.Start(); err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		return Result{}, fmt.Errorf("start the speech worker: %w", err)
	}
	sent := json.NewEncoder(input).Encode(job)
	err = command.Wait()
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return Result{}, &crashError{cause: err, note: strings.TrimSpace(string(note.data))}
	}
	if err = errors.Join(sent, err); err != nil {
		return Result{}, fmt.Errorf("run the speech worker: %w", err)
	}
	var answer reply
	if err := json.Unmarshal(output.Bytes(), &answer); err != nil {
		return Result{}, fmt.Errorf("read the speech worker: %w", err)
	}
	if answer.Error != "" {
		return Result{}, errors.New(answer.Error)
	}
	return answer.Result, nil
}

type headWriter struct{ data []byte }

func (h *headWriter) Write(data []byte) (int, error) {
	h.data = append(h.data, data[:min(len(data), crashNoteBytes-len(h.data))]...)
	return len(data), nil
}

func Work(input io.Reader, output io.Writer, read Reader) error {
	decoder := json.NewDecoder(input)
	var job Job
	if err := decoder.Decode(&job); err != nil {
		return err
	}
	go func() {
		_, _ = io.Copy(io.Discard, input)
		os.Exit(1)
	}()
	var answer reply
	var err error
	if answer.Result, err = recognize(context.Background(), job, read); err != nil {
		answer.Error = err.Error()
	}
	return json.NewEncoder(output).Encode(answer)
}

func recognize(ctx context.Context, job Job, read Reader) (Result, error) {
	if job.Plain {
		whisper.DisableVectors()
	}
	model, err := whisper.Load(job.Model)
	if err != nil {
		return Result{}, fmt.Errorf("load the speech model: %w", err)
	}
	samples, err := read(ctx, job)
	if err != nil || len(samples) == 0 {
		return Result{}, err
	}
	return model.Transcribe(ctx, samples, job.Threads)
}
