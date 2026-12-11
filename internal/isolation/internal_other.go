//go:build !linux && !darwin && !windows

package isolation

import (
	"context"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"os/exec"
)

func internal(context.Context, *exec.Cmd, usage.Policy, string) (func(), error) {
	return nil, fmt.Errorf("Internal filesystem isolation is unavailable on this platform")
}

func windowsAvailable() bool { return false }
