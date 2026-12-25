//go:build !linux && !darwin

package webbridge

import (
	"fmt"
	"os/exec"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/portrelay"
)

func isolateNetwork(*exec.Cmd, string, namespace, portrelay.Access) error {
	return fmt.Errorf("managed process network isolation is unavailable on this platform")
}

func RunBrowserChild([]string) error {
	return fmt.Errorf("browser namespace child is available only on Linux")
}
