package install

import (
	"context"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

const releaseAsset = "solomonh"

// VerifyRunning checks that the running helper is the current signed release.
func VerifyRunning(ctx context.Context, version string) error {
	return updater.VerifyRunningExecutable(ctx, version, releaseAsset)
}

// VerifyInstalled checks that the helper at path is the current signed release.
func VerifyInstalled(ctx context.Context, path string) error {
	return updater.VerifySignedFile(ctx, path, releaseAsset)
}
