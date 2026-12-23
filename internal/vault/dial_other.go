//go:build !windows && !linux && !darwin

package vault

import (
	"context"
	"errors"
	"io"
	"os"
)

func dialService(context.Context) (io.ReadWriteCloser, error) {
	return nil, errors.New("the solomonh vault service is not available on this platform")
}

func dialLauncher(ctx context.Context) (io.ReadWriteCloser, error) { return dialService(ctx) }

func launchFiles(Launch) ([]*os.File, error) { return nil, nil }

// Installed reports whether this system has the vault service.
func Installed() bool { return false }
