package app

import (
	"context"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
)

func launchPermissionHelper(ctx context.Context, path string, args []string) error {
	return agentpermissions.Elevate(ctx, path, args)
}
