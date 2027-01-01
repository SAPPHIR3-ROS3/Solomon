package mcp

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"solomon/internal/logging"
)

const (
	listenMethod         = "subscriptions/listen"
	listenAckMethod      = "notifications/subscriptions/acknowledged"
	catalogListenTimeout = 2 * time.Second
)

var errListenNotAccepted = errors.New("MCP server did not accept " + listenMethod)

type listenStream struct {
	acknowledged chan struct{}
	ended        chan struct{}
	ackOnce      sync.Once
	endOnce      sync.Once
	resources    []string
	err          error
}

func followListenStream(client *sdkmcp.Client) *listenStream {
	stream := &listenStream{acknowledged: make(chan struct{}), ended: make(chan struct{})}
	client.AddSendingMiddleware(func(next sdkmcp.MethodHandler) sdkmcp.MethodHandler {
		return func(ctx context.Context, method string, req sdkmcp.Request) (sdkmcp.Result, error) {
			result, err := next(ctx, method, req)
			if method == listenMethod {
				stream.endOnce.Do(func() {
					stream.err = err
					close(stream.ended)
				})
			}
			return result, err
		}
	})
	client.AddReceivingMiddleware(func(next sdkmcp.MethodHandler) sdkmcp.MethodHandler {
		return func(ctx context.Context, method string, req sdkmcp.Request) (sdkmcp.Result, error) {
			if method == listenAckMethod {
				stream.ackOnce.Do(func() {
					if params, ok := req.GetParams().(*sdkmcp.SubscriptionsAcknowledgedParams); ok && params != nil {
						stream.resources = params.Notifications.ResourceSubscriptions
					}
					close(stream.acknowledged)
				})
			}
			return next(ctx, method, req)
		}
	})
	return stream
}

func (s *listenStream) waitAcknowledged(ctx context.Context) error {
	select {
	case <-s.acknowledged:
		return nil
	case <-s.ended:
	case <-ctx.Done():
		return fmt.Errorf("waiting for the MCP server to acknowledge %s: %w", listenMethod, ctx.Err())
	}
	select {
	case <-s.acknowledged:
		return nil
	default:
	}
	if s.err != nil {
		return s.err
	}
	return errListenNotAccepted
}

func (s *listenStream) waitResource(ctx context.Context, uri string) error {
	if err := s.waitAcknowledged(ctx); err != nil {
		return fmt.Errorf("%w: %s", err, uri)
	}
	if len(s.resources) == 0 {
		return fmt.Errorf("%w: %s", errListenNotAccepted, uri)
	}
	return nil
}

func waitCatalogListener(ctx context.Context, server string, opts sdkmcp.ClientOptions, session *sdkmcp.ClientSession, stream *listenStream) {
	if !listensToCatalog(opts, session.InitializeResult()) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, catalogListenTimeout)
	defer cancel()
	if err := stream.waitAcknowledged(ctx); err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "MCP catalog listener unavailable", logging.LogOptions{Params: map[string]any{"server": server, "err": err.Error()}})
	}
}

func listensToCatalog(opts sdkmcp.ClientOptions, result *sdkmcp.InitializeResult) bool {
	if !modernResult(result) || result.Capabilities == nil {
		return false
	}
	caps := result.Capabilities
	return opts.ToolListChangedHandler != nil && caps.Tools != nil && caps.Tools.ListChanged ||
		opts.PromptListChangedHandler != nil && caps.Prompts != nil && caps.Prompts.ListChanged ||
		opts.ResourceListChangedHandler != nil && caps.Resources != nil && caps.Resources.ListChanged
}

func modernResult(result *sdkmcp.InitializeResult) bool {
	return result != nil && result.ProtocolVersion >= "2026-07-28"
}
