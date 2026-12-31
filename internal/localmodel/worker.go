package localmodel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

const crashNoteBytes = 2048

type Worker struct {
	name    string
	process *exec.Cmd
	kill    context.CancelFunc
	input   io.WriteCloser
	output  *json.Decoder
	note    *headWriter
}

type CrashError struct {
	Worker string
	Cause  error
	Note   string
}

func (e *CrashError) Error() string { return "the " + e.Worker + " stopped: " + e.Cause.Error() }

func Start(command string) (*Worker, error) {
	path, err := childproc.Self()
	if err != nil {
		return nil, err
	}
	ctx, kill := context.WithCancel(context.Background())
	worker := &Worker{name: strings.ReplaceAll(command, "-", " "), process: childproc.CommandContext(ctx, path, command), kill: kill, note: &headWriter{}}
	worker.process.Stderr = worker.note
	var output io.ReadCloser
	if worker.input, err = worker.process.StdinPipe(); err == nil {
		output, err = worker.process.StdoutPipe()
	}
	if err == nil {
		err = worker.process.Start()
	}
	if err != nil {
		kill()
		return nil, fmt.Errorf("start the %s: %w", worker.name, err)
	}
	worker.output = json.NewDecoder(output)
	return worker, nil
}

func (w *Worker) Ask(ctx context.Context, request, answer any) error {
	watching := context.AfterFunc(ctx, w.kill)
	err := json.NewEncoder(w.input).Encode(request)
	if err == nil {
		err = w.output.Decode(answer)
	}
	if !watching() {
		_ = w.Close()
		return ctx.Err()
	}
	if err == nil {
		return nil
	}
	ended := w.Close()
	var exit *exec.ExitError
	if errors.As(ended, &exit) {
		return &CrashError{Worker: w.name, Cause: ended, Note: strings.TrimSpace(string(w.note.data))}
	}
	return fmt.Errorf("run the %s: %w", w.name, errors.Join(err, ended))
}

func (w *Worker) Close() error {
	_ = w.input.Close()
	err := w.process.Wait()
	w.kill()
	return err
}

func Contained[Result any](run func(plain bool) (Result, error)) (Result, error) {
	result, err := run(false)
	var crash *CrashError
	if errors.As(err, &crash) {
		logging.Log(logging.WARNING_LOG_LEVEL, crash.Worker+" crashed, trying without vector instructions", logging.LogOptions{Params: map[string]any{"err": err.Error(), "stderr": crash.Note}})
		return run(true)
	}
	return result, err
}

type headWriter struct{ data []byte }

func (h *headWriter) Write(data []byte) (int, error) {
	h.data = append(h.data, data[:min(len(data), crashNoteBytes-len(h.data))]...)
	return len(data), nil
}
