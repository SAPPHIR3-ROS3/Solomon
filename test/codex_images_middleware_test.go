package test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/openai/codex"
	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

func TestChatGPTSubMiddlewareAddsCodexHeadersToImageRoutes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images/generations" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("chatgpt-account-id") != "account" || r.Header.Get("originator") != codex.Originator || r.Header.Get("authorization") != "Bearer token" {
			t.Errorf("missing Codex headers: %v", r.Header)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()
	client := openai.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("token"), option.WithMaxRetries(0), codex.WithChatGPTSubMiddleware("account"))
	var res map[string]any
	if err := client.Post(context.Background(), "images/generations", map[string]any{"model": "gpt-image-2", "prompt": "a fox"}, &res); err != nil {
		t.Fatal(err)
	}
}
