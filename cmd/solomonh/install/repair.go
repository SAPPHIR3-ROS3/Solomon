package install

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"solomon/cmd/solomonh/agentpermissions"
	"solomon/cmd/solomonh/service"
	"solomon/internal/vault"
)

func Repair(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if err := repair(ctx); err != nil {
		return fmt.Errorf("the vault service could not be repaired: %w; run in a terminal: solomon install-permission-helper", err)
	}
	return vault.ServiceReady(ctx)
}

func repair(ctx context.Context) error {
	if installed, err := agentpermissions.InstalledHelper(); err == nil {
		data, err := os.ReadFile(installed)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte(service.InstallCommand)) {
			return agentpermissions.Elevate(ctx, installed, []string{service.InstallCommand})
		}
	}
	release, err := latestRelease(ctx, "")
	if errors.Is(err, ErrNoSignedHelper) {
		return fmt.Errorf("release %s has no signed helper for this system", release.Tag)
	}
	if err != nil {
		return err
	}
	return Update(ctx, release, GraphicalElevation, io.Discard)
}
