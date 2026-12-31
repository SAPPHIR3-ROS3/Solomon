package speech

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/localmodel"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/neural"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/whisper"
)

const (
	SampleRate    = whisper.SampleRate
	WorkerCommand = "speech-worker"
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
	return localmodel.Contained(func(plain bool) (Result, error) {
		job.Plain = plain
		return runWorker(ctx, job)
	})
}

func runWorker(ctx context.Context, job Job) (Result, error) {
	worker, err := localmodel.Start(WorkerCommand)
	if err != nil {
		return Result{}, err
	}
	var answer reply
	if err := worker.Ask(ctx, job, &answer); err != nil {
		return Result{}, err
	}
	_ = worker.Close()
	if answer.Error != "" {
		return Result{}, errors.New(answer.Error)
	}
	return answer.Result, nil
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
		neural.DisableVectors()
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
