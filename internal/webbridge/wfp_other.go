//go:build !windows

package webbridge

import (
	"context"
	"fmt"
	"os/exec"
)

func RunWFPService(context.Context) error {
	return fmt.Errorf("WFP service is only supported on Windows")
}

func applyWFP(context.Context, *exec.Cmd) (func(), error) {
	return func() {}, nil
}
