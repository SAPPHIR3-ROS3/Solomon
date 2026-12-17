package host

import "context"

type branchKey struct{}

type waitKey struct{}

func WithBranch(ctx context.Context, branch int) context.Context {
	return context.WithValue(ctx, branchKey{}, branch)
}

func Branch(ctx context.Context) (int, bool) {
	branch, ok := ctx.Value(branchKey{}).(int)
	return branch, ok
}

func WithWaitHook(ctx context.Context, hook func(waiting bool)) context.Context {
	return context.WithValue(ctx, waitKey{}, hook)
}

func WaitHook(ctx context.Context) func(waiting bool) {
	hook, _ := ctx.Value(waitKey{}).(func(bool))
	return hook
}
