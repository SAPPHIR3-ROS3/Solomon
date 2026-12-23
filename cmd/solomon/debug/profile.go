package debug

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/profiling"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

const Usage = `usage: solomon debug profile [options]

Capture pprof profiles of the running daemon. Without a profile option it
captures the CPU for 30s, then the heap.

  --cpu [duration]     where CPU time is spent
  --locks [duration]   which locks slow the daemon; picks mutex or block itself
  --block [duration]   where goroutines wait on channels and locks
  --mutex [duration]   which code holds contended locks
  --heap               memory in use now
  --allocs             memory allocated since the daemon started
  --goroutine          what every goroutine is doing now
  --output <directory> where to save the files (default: current directory)

Durations go from 1s to 5m and default to 30s, for example --cpu 10s.`

type capture struct {
	kind     string
	duration time.Duration
}

func Run(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] != "profile" {
		return errors.New(Usage)
	}
	if slices.Contains(args[1:], "--help") || slices.Contains(args[1:], "-h") {
		_, err := fmt.Fprintln(stdout, Usage)
		return err
	}
	captures, directory, err := parseProfile(args[1:])
	if err != nil {
		return err
	}
	state, err := serverruntime.LoadRunningState(ctx)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("the Solomon daemon is not running; start it with: solomon server start")
	}
	if err != nil {
		return err
	}
	directory, err = filepath.Abs(directory)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	for _, item := range captures {
		if item.duration > 0 {
			fmt.Fprintf(stdout, "Capturing %s for %s...\n", item.kind, item.duration)
		}
		data, kind, err := profiling.Fetch(ctx, state.URL, item.kind, item.duration)
		if errors.Is(err, profiling.ErrUnsupported) {
			return fmt.Errorf("%w; update it, then run: solomon server restart", err)
		}
		if err != nil {
			return err
		}
		path := filepath.Join(directory, fmt.Sprintf("solomon-%s-%s.pprof", kind, time.Now().Format("20060102-150405")))
		if err := save(path, data); err != nil {
			return err
		}
		options := "-http=:"
		if item.kind == "locks" && kind == "block" {
			options += ` -focus="sync.*Mutex"`
		}
		fmt.Fprintf(stdout, "Saved %s profile: %s\n  go tool pprof %s \"%s\"\n", kind, path, options, path)
	}
	return nil
}

func parseProfile(args []string) ([]capture, string, error) {
	var captures []capture
	directory := "."
	for index := 0; index < len(args); index++ {
		value := ""
		if index+1 < len(args) && !strings.HasPrefix(args[index+1], "-") {
			value = args[index+1]
		}
		if args[index] == "--output" {
			if value == "" {
				return nil, "", fmt.Errorf("--output needs a directory\n\n%s", Usage)
			}
			directory = value
			index++
			continue
		}
		kind, isFlag := strings.CutPrefix(args[index], "--")
		if !isFlag || !slices.Contains(profiling.Kinds(), kind) {
			return nil, "", fmt.Errorf("unknown option %q\n\n%s", args[index], Usage)
		}
		if slices.ContainsFunc(captures, func(item capture) bool { return item.kind == kind }) {
			return nil, "", fmt.Errorf("--%s is repeated", kind)
		}
		item := capture{kind: kind}
		if profiling.Timed(kind) {
			item.duration = profiling.DefaultDuration
			if value != "" {
				duration, err := time.ParseDuration(value)
				if err != nil {
					return nil, "", fmt.Errorf("--%s: invalid duration %q, use a value such as 30s", kind, value)
				}
				if err := profiling.ValidateDuration(duration); err != nil {
					return nil, "", fmt.Errorf("--%s: %w", kind, err)
				}
				item.duration = duration
				index++
			}
		}
		captures = append(captures, item)
	}
	if len(captures) == 0 {
		captures = []capture{{kind: "cpu", duration: profiling.DefaultDuration}, {kind: "heap"}}
	}
	return captures, directory, nil
}

func save(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	return errors.Join(writeErr, file.Close())
}
