package test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhealth"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

const partialChunk = `data: {"id":"c","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"content":"partial"},"finish_reason":null}]}` + "\n\n"

const emptyAnswer = `data: {"id":"c","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\ndata: [DONE]\n\n"

func faultPolicy() config.APIResiliencePolicy {
	return config.APIResiliencePolicy{MaxRetries: 2, BaseDelay: time.Millisecond, MaxDelay: time.Millisecond, StreamIdleTimeout: 200 * time.Millisecond}
}

func faultyBackend(t *testing.T, fault http.HandlerFunc) (*llm.ResilientBackend, *atomic.Int32) {
	t.Helper()
	calls := new(atomic.Int32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			fault(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, openaiResilienceOKSSE())
	}))
	t.Cleanup(server.Close)
	client := openai.NewClient(option.WithBaseURL(server.URL), option.WithAPIKey("k"), option.WithMaxRetries(0), option.WithHTTPClient(llm.NewResilientHTTPClient(faultPolicy())))
	return llm.NewResilientBackend(&llm.OpenAIBackend{Client: client}, "fault.test", faultPolicy(), llm.NewCircuitRegistry()), calls
}

func faultTurn() llm.TurnRequest {
	return llm.TurnRequest{Model: "m", Messages: []chatstore.Message{{Role: "user", Content: "hi"}}}
}

func TestProviderFaultsAreRetried(t *testing.T) {
	stream := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, body)
		}
	}
	silent := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			stream(body)(w, r)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}
	}
	for name, tc := range map[string]struct {
		fault http.HandlerFunc
		calls int32
	}{
		"login page": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<html>sign in</html>")
		}, 2},
		"no body":             {stream(""), 2},
		"error object":        {stream(`{"error":{"message":"busy","type":"server_error"}}`), 2},
		"cut answer":          {stream(partialChunk), 2},
		"malformed chunk":     {stream(partialChunk + "data: {\"id\":\"c\",\"choices\":[{\"ind\n\n"), 2},
		"error event":         {stream(partialChunk + `data: {"error":{"message":"busy","type":"server_error"}}` + "\n\n"), 2},
		"gateway error event": {stream(partialChunk + `data: {"error":{"message":"Provider returned error","code":502}}` + "\n\n"), 2},
		"empty answer":        {stream(emptyAnswer), 2},
		"silent from start":   {silent(""), 2},
		"silent midway":       {silent(partialChunk), 2},
		"end marker only":     {stream(partialChunk + "data: [DONE]\n\n"), 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			backend, calls := faultyBackend(t, tc.fault)
			turn, err := backend.StreamTurn(context.Background(), faultTurn(), io.Discard, llm.StreamOpts{})
			want := "ok"
			if tc.calls == 1 {
				want = "partial"
			}
			if err != nil || turn.Content != want || calls.Load() != tc.calls {
				t.Fatalf("content=%q calls=%d err=%v", turn.Content, calls.Load(), err)
			}
		})
	}
}

func TestPermanentStreamErrorIsNotRetried(t *testing.T) {
	for _, payload := range []string{
		`{"message":"too long","type":"invalid_request_error","code":"context_length_exceeded"}`,
		`{"message":"no credit","code":402}`,
	} {
		backend, calls := faultyBackend(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"error\":"+payload+"}\n\n")
		})
		if _, err := backend.StreamTurn(context.Background(), faultTurn(), io.Discard, llm.StreamOpts{}); err == nil || calls.Load() != 1 {
			t.Fatalf("payload=%s calls=%d err=%v", payload, calls.Load(), err)
		}
	}
}

func TestClassifyConnectionFailures(t *testing.T) {
	for _, code := range []int{409, 425, 500, 520, 522, 524, 529} {
		if class, _, _ := llm.ClassifyAPIError(llm.NewProviderHTTPError(code, "x", 0), false); class != llm.ErrorRetryable {
			t.Errorf("status %d is not retried", code)
		}
	}
	for text, want := range map[string]struct {
		class  llm.ErrorClass
		status int
	}{
		"connect: network is unreachable":                               {llm.ErrorRetryable, 0},
		"connect: no route to host":                                     {llm.ErrorRetryable, 0},
		"lookup x on 127.0.0.53:53: server misbehaving":                 {llm.ErrorRetryable, 0},
		"http2: server sent GOAWAY and closed the connection":           {llm.ErrorRetryable, 0},
		"io: read/write on closed pipe":                                 {llm.ErrorRetryable, 0},
		"cursor login: refresh status 503: busy":                        {llm.ErrorRetryable, 503},
		`POST "http://x/v1": 401 Unauthorized {"message":"500 tokens"}`: {llm.ErrorPermanent, 401},
		"prompt is too long, 500 tokens over":                           {llm.ErrorPermanent, 0},
		"model gpt-503 is unknown":                                      {llm.ErrorPermanent, 0},
	} {
		if class, status, _ := llm.ClassifyAPIError(errors.New(text), false); class != want.class || status != want.status {
			t.Errorf("%s: class=%v status=%d", text, class, status)
		}
	}
	quota := &openai.Error{StatusCode: 429, Code: "insufficient_quota"}
	if class, _, _ := llm.ClassifyAPIError(quota, false); class != llm.ErrorPermanent {
		t.Error("exhausted credit is retried")
	}
}

func TestAttemptLimits(t *testing.T) {
	policy := config.APIResiliencePolicy{MaxRetries: 5, SlowRetries: 2, BaseDelay: time.Microsecond, MaxDelay: time.Microsecond}
	refused := &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
	for name, tc := range map[string]struct {
		host string
		err  error
		want int
	}{
		"remote refused": {"api.example.com", refused, 5},
		"local refused":  {"127.0.0.1:1234", refused, 2},
		"lan refused":    {"192.168.1.9:1234", refused, 2},
		"silence":        {"api.example.com", &networkhttp.IdleError{Limit: time.Second}, 2},
		"overloaded":     {"127.0.0.1:1234", llm.NewProviderHTTPError(503, "busy", 0), 5},
	} {
		calls := 0
		backend := llm.NewResilientBackend(retryNetworkBackend{complete: func() error {
			calls++
			return tc.err
		}}, tc.host, policy, llm.NewCircuitRegistry())
		if _, err := backend.CompleteText(context.Background(), llm.SimpleCompletionRequest{}); err == nil || calls != tc.want {
			t.Errorf("%s: calls=%d want=%d err=%v", name, calls, tc.want, err)
		}
	}
}

func TestTurnContinuesWhenInternetReturns(t *testing.T) {
	var online atomic.Bool
	checks := (&fakeNetwork{}).checks()
	checks.Online = func(context.Context) bool { return online.Load() }
	recovery := &networkhealth.Recovery{Checks: checks}
	calls := 0
	backend := llm.NewResilientBackend(retryNetworkBackend{complete: func() error {
		calls++
		if online.Load() {
			return nil
		}
		return &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "api.example.com", IsNotFound: true}}
	}}, "api.example.com", config.APIResiliencePolicy{MaxRetries: 2, BaseDelay: time.Microsecond, MaxDelay: time.Microsecond, OfflineWait: time.Minute}, llm.NewCircuitRegistry())
	backend.Recover = recovery.Recover
	waited := false
	backend.WaitOnline = func(ctx context.Context, limit time.Duration) bool {
		waited = true
		online.Store(true)
		return recovery.WaitOnline(ctx, limit)
	}
	if _, err := backend.CompleteText(context.Background(), llm.SimpleCompletionRequest{}); err != nil || !waited || calls != 3 {
		t.Fatalf("waited=%v calls=%d err=%v", waited, calls, err)
	}
}

func TestWaitOnlineStops(t *testing.T) {
	recovery := &networkhealth.Recovery{Checks: networkhealth.Checks{Online: func(context.Context) bool { return false }}}
	if recovery.WaitOnline(context.Background(), time.Millisecond) {
		t.Fatal("reported a connection that never returned")
	}
}

type partialOutputBackend struct {
	retryNetworkBackend
	calls  *int
	output string
}

func (b partialOutputBackend) StreamTurn(_ context.Context, _ llm.TurnRequest, _ io.Writer, opts llm.StreamOpts) (llm.AssistantTurnResult, error) {
	*b.calls++
	if *b.calls > 1 {
		return llm.AssistantTurnResult{Content: "ok", FinishReason: "stop"}, nil
	}
	if b.output != "" {
		opts.OnDelta("content", b.output)
	}
	return llm.AssistantTurnResult{}, fmt.Errorf("Cursor Agent stream: %w", io.ErrUnexpectedEOF)
}

func TestDeliveredOutputIsNotReplayed(t *testing.T) {
	for output, want := range map[string]int{"": 2, "partial": 1} {
		calls := 0
		backend := llm.NewResilientBackend(partialOutputBackend{calls: &calls, output: output}, "cursor.test", faultPolicy(), llm.NewCircuitRegistry())
		backend.KeepOutput = true
		_, err := backend.StreamTurn(context.Background(), faultTurn(), io.Discard, llm.StreamOpts{})
		if calls != want || (err == nil) != (want == 2) {
			t.Errorf("output=%q calls=%d err=%v", output, calls, err)
		}
	}
}

func TestSlowHeadersGetMoreTime(t *testing.T) {
	t.Parallel()
	const limit = 500 * time.Millisecond
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			<-r.Context().Done()
			return
		}
		select {
		case <-r.Context().Done():
		case <-time.After(limit + 50*time.Millisecond):
		}
	}))
	defer server.Close()
	policy := faultPolicy()
	policy.ConnectTimeout = limit
	policy.StreamIdleTimeout = 0
	client := llm.NewResilientHTTPClient(policy)
	if _, err := client.Get(server.URL); err == nil || !strings.Contains(err.Error(), "awaiting response headers") {
		t.Fatalf("first attempt: %v", err)
	}
	client.Transport.(interface{ PrepareRetry() }).PrepareRetry()
	response, err := client.Get(server.URL)
	if err != nil {
		t.Fatalf("second attempt: %v", err)
	}
	response.Body.Close()
}

func TestStreamLimitsConfiguration(t *testing.T) {
	p := config.EffectiveAPIResilience(nil)
	if p.StreamIdleTimeout != 5*time.Minute || p.OfflineWait != 5*time.Minute || p.SlowRetries != config.DefaultAPISlowRetries {
		t.Fatalf("defaults: %+v", p)
	}
	p = config.EffectiveAPIResilience(&config.Root{APIResilience: config.APIResilienceConfig{MaxRetries: 8, StreamIdleSec: -1, OfflineWaitSec: 9999}})
	if p.StreamIdleTimeout != 0 || p.OfflineWait != time.Hour || p.SlowRetries != 0 || p.MaxRetries != 8 {
		t.Fatalf("configured: %+v", p)
	}
}
