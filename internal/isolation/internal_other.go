//go:build !linux && !darwin && !windows

package isolation

import (
	"context"
	"fmt"
	"os/exec"
	"solomon/internal/usage"
)

func internal(context.Context, *exec.Cmd, usage.Policy, string) (func(), error) {
	return nil, fmt.Errorf("Internal filesystem isolation is unavailable on this platform")
}

func windowsAvailable() bool { return false }
