package installprogress

import (
	"io"
	"os"
)

const QuietFlag = "--quiet"

func Quiet(args []string) (rest []string, finish func(failed bool)) {
	if len(args) == 0 || args[len(args)-1] != QuietFlag {
		return args, func(bool) {}
	}
	rest = args[:len(args)-1]
	capture, err := os.CreateTemp("", "solomon-build-*.log")
	if err != nil {
		return rest, func(bool) {}
	}
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = capture, capture
	return rest, func(failed bool) {
		os.Stdout, os.Stderr = stdout, stderr
		if failed {
			if _, err := capture.Seek(0, io.SeekStart); err == nil {
				_, _ = io.Copy(stderr, capture)
			}
		}
		_ = capture.Close()
		_ = os.Remove(capture.Name())
	}
}
