package networkhttp

import (
	"context"
	"errors"
	"syscall"
)

const wsaConnectionRefused = syscall.Errno(10061)

type probeKey struct{}

func Probe(ctx context.Context) context.Context {
	return context.WithValue(ctx, probeKey{}, true)
}

func expectedRefusal(ctx context.Context, err error) bool {
	return ctx.Value(probeKey{}) != nil &&
		(errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, wsaConnectionRefused))
}
