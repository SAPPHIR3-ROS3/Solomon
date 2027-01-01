package cursor

import (
	"context"

	"solomon/internal/config"
)

func EnsureSidecarIfConfigured(ctx context.Context, cfg *config.Root, cwd string, out BootstrapIO) error {
	return WaitSidecarIfConfigured(ctx, cfg, cwd, out)
}
