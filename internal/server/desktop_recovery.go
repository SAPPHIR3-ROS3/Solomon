package server

import (
	"context"
	"errors"
	"sync"
	"time"
)

const desktopRecoveryTimeout = 45 * time.Second
const desktopRecoveryCooldown = 5 * time.Second

var errDesktopRecoveryUnavailable = errors.New("daemon recovery is unavailable")

type desktopRecoveryCall struct {
	done chan struct{}
	err  error
}

var desktopRecovery struct {
	mu          sync.Mutex
	recover     func(context.Context) error
	inflight    *desktopRecoveryCall
	lastFailure time.Time
	lastErr     error
}

func SetDesktopRecovery(recover func(context.Context) error) {
	desktopRecovery.mu.Lock()
	defer desktopRecovery.mu.Unlock()
	desktopRecovery.recover = recover
	desktopRecovery.lastFailure = time.Time{}
	desktopRecovery.lastErr = nil
}

func recoverDesktopDaemon(ctx context.Context) error {
	desktopRecovery.mu.Lock()
	call := desktopRecovery.inflight
	if call == nil {
		if desktopRecovery.recover == nil {
			desktopRecovery.mu.Unlock()
			return errDesktopRecoveryUnavailable
		}
		if time.Since(desktopRecovery.lastFailure) < desktopRecoveryCooldown {
			err := desktopRecovery.lastErr
			desktopRecovery.mu.Unlock()
			return err
		}
		call = &desktopRecoveryCall{done: make(chan struct{})}
		desktopRecovery.inflight = call
		go runDesktopRecovery(call, desktopRecovery.recover)
	}
	desktopRecovery.mu.Unlock()
	select {
	case <-call.done:
		return call.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func runDesktopRecovery(call *desktopRecoveryCall, recover func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.Background(), desktopRecoveryTimeout)
	call.err = recover(ctx)
	cancel()
	desktopRecovery.mu.Lock()
	desktopRecovery.inflight = nil
	if call.err != nil {
		desktopRecovery.lastFailure = time.Now()
		desktopRecovery.lastErr = call.err
	}
	desktopRecovery.mu.Unlock()
	close(call.done)
}
