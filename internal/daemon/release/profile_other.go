//go:build !windows

package release

import (
	"context"
	"io"
)

func updateShellProfile(context.Context, io.Writer) {}
