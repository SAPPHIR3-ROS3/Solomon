package approvalwait

import (
	"context"
	"sync"
)

type hookKey struct{}

func With(ctx context.Context, hook func(waiting bool)) context.Context {
	if hook == nil {
		return ctx
	}
	if outer, ok := ctx.Value(hookKey{}).(func(bool)); ok {
		inner := hook
		hook = func(waiting bool) {
			inner(waiting)
			outer(waiting)
		}
	}
	return context.WithValue(ctx, hookKey{}, hook)
}

func Begin(ctx context.Context) func() {
	hook, ok := ctx.Value(hookKey{}).(func(bool))
	if !ok {
		return func() {}
	}
	hook(true)
	var once sync.Once
	return func() { once.Do(func() { hook(false) }) }
}
