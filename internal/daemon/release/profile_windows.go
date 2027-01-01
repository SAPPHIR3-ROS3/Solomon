//go:build windows

package release

import (
	"context"
	"fmt"
	"io"

	"solomon/internal/updater"
)

func updateShellProfile(ctx context.Context, out io.Writer) {
	if err := updater.UpdateShellProfile(ctx, out); err != nil {
		fmt.Fprintf(out, "Warning: PowerShell profile update failed: %v\n", err)
	}
}
