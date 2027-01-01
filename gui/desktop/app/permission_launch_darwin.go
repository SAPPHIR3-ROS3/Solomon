package app

import (
	"context"
	"solomon/cmd/solomonh/agentpermissions"
)

func launchPermissionHelper(ctx context.Context, path string, args []string) error {
	return agentpermissions.Elevate(ctx, path, args)
}
