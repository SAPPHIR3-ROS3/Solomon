package networkhttp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const maxHeaderTimeout = 2 * time.Minute

// IdleError reports a response that stopped sending data without ending.
type IdleError struct{ Limit time.Duration }

func (e *IdleError) Error() string   { return fmt.Sprintf("the provider sent no data for %s", e.Limit) }
func (e *IdleError) Timeout() bool   { return true }
func (e *IdleError) Temporary() bool { return true }

// IdleTransport ends responses whose body stays silent for longer than Limit.
type IdleTransport struct {
	*Transport
	Limit time.Duration
}

func (t *IdleTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.Limit <= 0 {
		return t.Transport.RoundTrip(req)
	}
	ctx, cancel := context.WithCancelCause(req.Context())
	response, err := t.Transport.RoundTrip(req.WithContext(ctx))
	if err != nil {
		cancel(nil)
		return nil, err
	}
	response.Body = &idleBody{ReadCloser: response.Body, ctx: ctx, cancel: cancel, limit: t.Limit}
	return response, nil
}

type idleBody struct {
	io.ReadCloser
	ctx    context.Context
	cancel context.CancelCauseFunc
	limit  time.Duration
}

func (b *idleBody) Read(p []byte) (int, error) {
	timer := time.AfterFunc(b.limit, func() { b.cancel(&IdleError{b.limit}) })
	n, err := b.ReadCloser.Read(p)
	timer.Stop()
	var idle *IdleError
	if err != nil && !errors.Is(err, io.EOF) && errors.As(context.Cause(b.ctx), &idle) {
		return n, idle
	}
	return n, err
}

func (b *idleBody) Close() error {
	b.cancel(nil)
	return b.ReadCloser.Close()
}

// allowSlowerHeaders gives the next attempt more time after a server accepted
// the request but had not answered yet, as with a model that is still loading.
func (t *Transport) allowSlowerHeaders(used time.Duration, err error) {
	if err == nil || used <= 0 || used >= maxHeaderTimeout || !strings.Contains(err.Error(), "timeout awaiting response headers") {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.base.ResponseHeaderTimeout == used {
		t.base.ResponseHeaderTimeout = min(2*used, maxHeaderTimeout)
	}
}
