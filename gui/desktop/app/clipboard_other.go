//go:build !linux || !cgo || (!dev && !production) || bindings

package app

import (
	"context"

	"solomon/internal/clipboard"
)

func readDesktopClipboardImage(ctx context.Context) ([]byte, error) {
	return clipboard.ReadImage(ctx)
}
