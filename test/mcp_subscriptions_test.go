package test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"solomon/internal/mcp"
)

const subscribedMemo = "memo:///one"

func newSubscriptionMCPServer(t *testing.T, subscribe func(context.Context, *sdkmcp.SubscribeRequest) error) (*sdkmcp.Server, *droppingMCPHandler, *httptest.Server) {
	t.Helper()
	options := &sdkmcp.ServerOptions{}
	if subscribe != nil {
		options.SubscribeHandler = subscribe
		options.UnsubscribeHandler = func(context.Context, *sdkmcp.UnsubscribeRequest) error { return nil }
	}
	server := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "subscription-test", Version: "1"}, options)
	server.AddResource(&sdkmcp.Resource{URI: subscribedMemo, Name: "one"}, func(context.Context, *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
		return &sdkmcp.ReadResourceResult{}, nil
	})
	handler := &droppingMCPHandler{delegate: sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server {
		return server
	}, &sdkmcp.StreamableHTTPOptions{Stateless: true, PropagateRequestCancellation: true})}
	httpServer := httptest.NewServer(handler)
	t.Cleanup(func() {
		httpServer.CloseClientConnections()
		httpServer.Close()
	})
	return server, handler, httpServer
}

func subscriptionManager(t *testing.T, ctx context.Context, url string, updated func()) *mcp.Manager {
	t.Helper()
	options := &mcp.ManagerOptions{DisableCatalogSubscriptions: true}
	options.ClientOptions.ResourceUpdatedHandler = func(context.Context, *sdkmcp.ResourceUpdatedNotificationRequest) {
		if updated != nil {
			updated()
		}
	}
	mgr := mcp.NewManagerWithOptions(ctx, &mcp.Config{Servers: []mcp.ServerConfig{{
		Name: "subscriptions",
		Type: mcp.TransportStreamableHTTP,
		URL:  url,
	}}}, nil, options)
	t.Cleanup(func() { _ = mgr.Close() })
	return mgr
}

func TestMCPManagerReportsRejectedSubscription(t *testing.T) {
	for name, test := range map[string]struct {
		subscribe func(context.Context, *sdkmcp.SubscribeRequest) error
		want      string
	}{
		"refused by the server":  {func(context.Context, *sdkmcp.SubscribeRequest) error { return errors.New("memo is private") }, "memo is private"},
		"unsupported capability": {nil, "did not accept"},
	} {
		t.Run(name, func(t *testing.T) {
			_, handler, httpServer := newSubscriptionMCPServer(t, test.subscribe)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			mgr := subscriptionManager(t, ctx, httpServer.URL, nil)
			err := mgr.Subscribe(ctx, "subscriptions", subscribedMemo)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Subscribe() = %v, want %q", err, test.want)
			}
			if got := handler.listenerCalls.Load(); got != 1 {
				t.Fatalf("listeners = %d, want 1", got)
			}
		})
	}
}

func TestMCPManagerReopensDroppedSubscriptionStream(t *testing.T) {
	accepted := make(chan struct{}, 8)
	server, handler, httpServer := newSubscriptionMCPServer(t, func(context.Context, *sdkmcp.SubscribeRequest) error {
		accepted <- struct{}{}
		return nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var updates atomic.Int32
	mgr := subscriptionManager(t, ctx, httpServer.URL, func() { updates.Add(1) })
	if err := mgr.Subscribe(ctx, "subscriptions", subscribedMemo); err != nil {
		t.Fatalf("Subscribe() = %v", err)
	}
	<-accepted
	httpServer.CloseClientConnections()
	select {
	case <-accepted:
	case <-ctx.Done():
		t.Fatal("dropped subscription stream was not reopened")
	}
	if got := handler.listenerCalls.Load(); got != 2 {
		t.Fatalf("listeners = %d, want 2", got)
	}
	waitForMCPFeatureCondition(t, func() bool {
		_ = server.ResourceUpdated(ctx, &sdkmcp.ResourceUpdatedNotificationParams{URI: subscribedMemo})
		return updates.Load() > 0
	}, "update after the stream was reopened")
	if err := mgr.Unsubscribe(ctx, "subscriptions", subscribedMemo); err != nil {
		t.Fatalf("Unsubscribe() = %v", err)
	}
}
