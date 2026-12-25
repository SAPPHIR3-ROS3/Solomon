//go:build !windows

package isolation

import "context"

func BeginShellBatch(ctx context.Context) (context.Context, func()) {
	return ctx, func() {}
}

func ServeInChatSandbox(ctx context.Context, _ string) (context.Context, func()) {
	return ctx, func() {}
}

func JoinChatSandbox(ctx context.Context, _ string) context.Context { return ctx }
