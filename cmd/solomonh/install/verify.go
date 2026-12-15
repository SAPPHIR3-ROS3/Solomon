package install

import (
	"context"
	"os"
	"runtime"
)

func VerifyRunning(ctx context.Context, version string) error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	if runtime.GOOS == "linux" {
		path = "/proc/self/exe"
	}
	return verifyFile(ctx, path, version)
}

func VerifyInstalled(ctx context.Context, path string) error {
	return verifyFile(ctx, path, "")
}
