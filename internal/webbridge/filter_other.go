//go:build !windows

package webbridge

import (
	"context"
	"fmt"
	"os/exec"
)

func applyWFP(context.Context, *exec.Cmd) (func(), error) {
	return nil, fmt.Errorf("Windows Filtering Platform is unavailable on this platform")
}

func LogSchannelFailure(context.Context, *exec.Cmd, string) {}
