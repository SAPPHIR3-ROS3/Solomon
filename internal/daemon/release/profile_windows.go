//go:build windows

package release

import (
	"context"
	"fmt"
	"io"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func updateShellProfile(ctx context.Context, out io.Writer) {
	if err := updater.UpdateShellProfile(ctx, out); err != nil {
		fmt.Fprintf(out, "Warning: PowerShell profile update failed: %v\n", err)
	}
}
