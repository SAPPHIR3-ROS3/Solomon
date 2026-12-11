//go:build !linux && !darwin && !windows

package agentpermissions

import (
	"context"
	"fmt"
)

func Elevate(context.Context, string, []string) error {
	return fmt.Errorf("system permission authorization is unavailable on this platform")
}
