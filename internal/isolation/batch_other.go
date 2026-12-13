//go:build !windows

package isolation

import "context"

func BeginShellBatch(ctx context.Context) (context.Context, func()) {
	return ctx, func() {}
}
