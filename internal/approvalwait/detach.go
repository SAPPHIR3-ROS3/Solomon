package approvalwait

import "context"

func Detach(ctx context.Context) context.Context {
	return context.WithValue(ctx, hookKey{}, nil)
}
