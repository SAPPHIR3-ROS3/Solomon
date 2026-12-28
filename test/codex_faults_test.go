package test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/openai/codex"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

func TestChatGPTSubFaultsAreRetried(t *testing.T) {
	registry := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"version":"0.999.0"}`)
	}))
	defer registry.Close()
	previous := codex.CodexVersionRegistryURL
	codex.CodexVersionRegistryURL = registry.URL
	defer func() { codex.CodexVersionRegistryURL = previous }()

	const delta = `data: {"type":"response.output_text.delta","delta":"partial"}` + "\n\n"
	const complete = `data: {"type":"response.output_text.delta","delta":"ok"}` + "\n\n" +
		`data: {"type":"response.completed","response":{"id":"r","status":"completed","usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}` + "\n\n"
	for name, tc := range map[string]struct {
		contentType, body string
		status            int
		silent            bool
	}{
		"overloaded":    {"application/json", `{"error":{"message":"busy"}}`, 529, false},
		"login page":    {"text/html", "<html>sign in</html>", 200, false},
		"no body":       {"text/event-stream", "", 200, false},
		"cut answer":    {"text/event-stream", delta, 200, false},
		"failed":        {"text/event-stream", delta + `data: {"type":"response.failed","response":{"error":{"code":"server_error","message":"busy"}}}` + "\n\n", 200, false},
		"silent midway": {"text/event-stream", delta, 200, true},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if calls > 1 {
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = io.WriteString(w, complete)
					return
				}
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
				if tc.silent {
					w.(http.Flusher).Flush()
					<-r.Context().Done()
				}
			}))
			defer server.Close()
			target, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			network := llm.NewResilientHTTPClient(faultPolicy()).Transport
			client := openai.NewClient(option.WithAPIKey("offline-test"), option.WithMaxRetries(0), codex.WithChatGPTSubMiddleware("account"),
				option.WithHTTPClient(&http.Client{Transport: codexNetworkRoundTrip(func(req *http.Request) (*http.Response, error) {
					local := req.Clone(req.Context())
					local.URL.Scheme, local.URL.Host = target.Scheme, target.Host
					return network.RoundTrip(local)
				})}))
			backend := llm.NewResilientBackend(&llm.OpenAIBackend{Client: client}, "chatgpt.test", faultPolicy(), llm.NewCircuitRegistry())
			turn, err := backend.StreamTurn(context.Background(), faultTurn(), io.Discard, llm.StreamOpts{})
			if err != nil || turn.Content != "ok" || calls != 2 {
				t.Fatalf("content=%q calls=%d err=%v", turn.Content, calls, err)
			}
		})
	}
}
