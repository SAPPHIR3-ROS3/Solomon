//go:build !linux && !darwin && !windows

package updater

import (
	"context"
	"fmt"
	"io"
)

func installProtectedPermissionHelper(context.Context, string, string, bool, io.Writer) error {
	return fmt.Errorf("protected helper installation is unavailable on this system")
}
