package virtualization

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

const outputLimit = 1 << 20

type tailBuffer struct {
	mu        sync.Mutex
	data      []byte
	truncated bool
}

func (b *tailBuffer) Write(chunk []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, chunk...)
	if len(b.data) > 2*outputLimit {
		b.trim()
	}
	return len(chunk), nil
}

func (b *tailBuffer) trim() {
	if excess := len(b.data) - outputLimit; excess > 0 {
		b.data = append(b.data[:0], b.data[excess:]...)
		b.truncated = true
	}
}

func execute(ctx context.Context, dir string, words ...string) (Result, error) {
	path, err := exec.LookPath(words[0])
	if err != nil {
		return Result{}, fmt.Errorf("%s is not installed or not in PATH", words[0])
	}
	cmd := childproc.CommandContext(ctx, path, words[1:]...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	cmd.WaitDelay = 5 * time.Second
	output := &tailBuffer{}
	cmd.Stdout, cmd.Stderr = output, output
	err = cmd.Run()
	output.trim()
	result := Result{Output: strings.ToValidUTF8(string(output.data), "\uFFFD"), Truncated: output.truncated}
	if ctx.Err() != nil {
		return result, fmt.Errorf("%s: %w: %s", words[0], ctx.Err(), lastLines(result.Output))
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		result.Exit = exit.ExitCode()
		return result, nil
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return result, err
}

func succeed(ctx context.Context, dir string, words ...string) (Result, error) {
	result, err := execute(ctx, dir, words...)
	if err == nil && result.Exit != 0 {
		err = fmt.Errorf("%s exited with %d: %s", words[0], result.Exit, lastLines(result.Output))
	}
	return result, err
}

func lastLines(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	return strings.Join(lines[max(0, len(lines)-10):], "\n")
}

func Quote(words []string) string {
	quoted := make([]string, len(words))
	for i, word := range words {
		quoted[i] = word
		if word == "" || strings.ContainsAny(word, " \t\r\n\"'$`\\;&|<>()*?[]{}#~!") {
			quoted[i] = strconv.Quote(word)
		}
	}
	return strings.Join(quoted, " ")
}

func commandPlan(dir, network string, strict bool, words ...string) Plan {
	run := execute
	if strict {
		run = succeed
	}
	return Plan{Command: Quote(words), Network: network, Run: func(ctx context.Context) (Result, error) {
		return run(ctx, dir, words...)
	}}
}

func rows(output string, fields int) [][]string {
	var result [][]string
	for line := range strings.Lines(output) {
		row := strings.SplitN(strings.TrimRight(line, "\r\n"), "\t", fields)
		if len(row) == fields {
			result = append(result, row)
		}
	}
	return result
}
