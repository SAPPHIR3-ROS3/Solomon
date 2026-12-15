//go:build !linux && !darwin && !windows

package install

import (
	"context"
	"fmt"
	"io"
)

func installProtected(context.Context, string, string, bool, Elevation, io.Writer) error {
	return fmt.Errorf("protected helper installation is unavailable on this system")
}

func ensureFilterService(context.Context, string, io.Writer) error { return nil }
