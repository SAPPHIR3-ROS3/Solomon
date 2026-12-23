//go:build !windows

package vault

import (
	"context"
	"errors"
	"io"
)

func dialService(context.Context) (io.ReadWriteCloser, error) {
	return nil, errors.New("the solomonh vault service is not available on this platform yet")
}

func dialLauncher(ctx context.Context) (io.ReadWriteCloser, error) { return dialService(ctx) }
