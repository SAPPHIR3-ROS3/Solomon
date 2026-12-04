//go:build !linux && !darwin && !windows

package app

import (
	"context"
	"fmt"
)

func launchPermissionHelper(context.Context, string, []string) error {
	return fmt.Errorf("desktop elevation is unavailable on this system")
}
