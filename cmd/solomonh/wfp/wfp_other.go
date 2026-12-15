//go:build !windows

package wfp

import (
	"context"
	"fmt"
	"os/exec"
)

// RunService is only available on Windows.
func RunService(context.Context) error {
	return fmt.Errorf("WFP service is only supported on Windows")
}

// Apply does nothing outside Windows.
func Apply(*exec.Cmd) (func(), error) {
	return func() {}, nil
}
