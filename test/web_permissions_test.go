package test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"

	"context"
	"fmt"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
)

func TestWebPermissionDefaultsAndCeiling(t *testing.T) {
	policy := config.CompiledAgentPermissionPolicy()
	if policy.Web != "ask" || policy.MaxWeb != "ask-new-links" || policy.Files != "workspace" {
		t.Fatalf("unexpected defaults: %+v", policy)
	}
	if _, err := policy.ResolveWebAccess("open"); err == nil {
		t.Fatal("Open web exceeds the initial maximum")
	}
}

func TestWebPermissionRedirectWaitsForDecision(t *testing.T) {
	var visits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		visits.Add(1)
		fmt.Fprint(w, "destination")
	}))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/docs/example", http.StatusFound)
	}))
	defer origin.Close()

	var broker webaccess.Broker
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ctx = webaccess.WithPolicy(ctx, "ask", broker.Approver("chat"))
	done := make(chan error, 1)
	go func() { _, err := webfetch.FetchURL(ctx, origin.URL, 3, nil); done <- err }()
	initial := waitForWebApproval(t, &broker, "chat")
	if len(initial.Redirects) != 0 {
		t.Fatalf("initial request: %+v", initial)
	}
	if err := broker.Decide("chat", initial.ID, "once", ""); err != nil {
		t.Fatal(err)
	}
	redirect := waitForWebApproval(t, &broker, "chat")
	if visits.Load() != 0 || len(redirect.Redirects) != 1 || redirect.Redirects[0].Status != http.StatusFound {
		t.Fatalf("redirect visited before approval or missing trace: %+v, visits=%d", redirect, visits.Load())
	}
	if err := broker.Decide("chat", redirect.ID, "deny", ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil || visits.Load() != 0 {
		t.Fatalf("denied redirect returned %v, visits=%d", err, visits.Load())
	}
}

func TestWebPermissionWaitDoesNotConsumeRequestTimeout(t *testing.T) {
	for _, name := range []string{"fetchWeb", "httpRequest"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var visited atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				visited.Add(1)
				if r.URL.Path == "/" {
					http.Redirect(w, r, "/destination", http.StatusFound)
					return
				}
				fmt.Fprint(w, "destination")
			}))
			defer server.Close()
			var broker webaccess.Broker
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			ctx = webaccess.WithPolicy(ctx, "ask", broker.Approver("chat"))
			args, err := json.Marshal(map[string]any{"url": server.URL, "intent": "verify approval timing", "timeoutSeconds": 1})
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := tools.Exec(ctx, &tools.Env{AllowDeferredTools: true}, "agent", tooling.Invocation{Name: name, Args: args})
				done <- err
			}()
			for hop := range 2 {
				pending := waitForWebApproval(t, &broker, "chat")
				if pending.Intent != "verify approval timing" {
					t.Fatalf("hop %d: unexpected approval intent %q", hop, pending.Intent)
				}
				time.Sleep(1100 * time.Millisecond)
				if got := visited.Load(); got != int32(hop) {
					t.Fatalf("hop %d: server visited %d times before approval", hop, got)
				}
				if err := broker.Decide("chat", pending.ID, "once", ""); err != nil {
					t.Fatal(err)
				}
			}
			if err := <-done; err != nil || visited.Load() != 2 {
				t.Fatalf("approved request: visits=%d, err=%v", visited.Load(), err)
			}
		})
	}
}

func TestWebPermissionRequestTimesOutWhileReadingApprovedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "partial")
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ctx = webaccess.WithPolicy(ctx, "ask", func(context.Context, webaccess.Request, string) error { return nil })
	args, err := json.Marshal(map[string]any{"url": server.URL, "intent": "verify response timeout", "timeoutSeconds": 1})
	if err != nil {
		t.Fatal(err)
	}
	_, err = tools.Exec(ctx, &tools.Env{AllowDeferredTools: true}, "agent", tooling.Invocation{Name: "httpRequest", Args: args})
	if !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		t.Fatalf("expected request timeout before the parent deadline, got %v", err)
	}
}

func TestWebPermissionSectionAndGlobalRevocation(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	var broker webaccess.Broker
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	check := func(b *webaccess.Broker, chat, url string) error {
		return webaccess.Check(webaccess.WithPolicy(ctx, "ask-new-links", b.Approver(chat)), webaccess.Request{URL: url, Method: http.MethodPost})
	}
	done := make(chan error, 1)
	go func() { done <- check(&broker, "one", "https://project.example.com/docs/install/linux") }()
	prompt := waitForWebApproval(t, &broker, "one")
	if err := broker.Decide("one", prompt.ID, "section", "https://example.com"); err == nil {
		t.Fatal("accepted a section outside the approval candidates")
	}
	if err := broker.Decide("one", prompt.ID, "section", "https://project.example.com/docs"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var restarted webaccess.Broker
	if err := check(&restarted, "two", "https://project.example.com/docs/install/mac"); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"https://other.example.com/docs/install/mac", "https://project.example.com/docs-old", "https://project.example.com/docs/%2e%2e/private"} {
		go func() { done <- check(&restarted, "two", raw) }()
		blocked := waitForWebApproval(t, &restarted, "two")
		if err := restarted.Decide("two", blocked.ID, "deny", ""); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err == nil {
			t.Fatalf("approved %s outside allowed scope", raw)
		}
	}
	grants, err := restarted.Grants()
	if err != nil || len(grants) != 1 {
		t.Fatalf("global approvals = %v, %v", grants, err)
	}
	if err := restarted.Revoke(grants[0]); err != nil {
		t.Fatal(err)
	}
	go func() { done <- check(&restarted, "two", "https://project.example.com/docs/install/mac") }()
	revoked := waitForWebApproval(t, &restarted, "two")
	if err := restarted.Decide("two", revoked.ID, "chat-section", revoked.Sections[0]); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var reopened webaccess.Broker
	if err := check(&reopened, "two", "https://project.example.com/docs/install/windows"); err != nil {
		t.Fatal(err)
	}
	if grants, err := restarted.Grants(); err != nil || len(grants) != 0 {
		t.Fatalf("chat approval persisted globally: %v, %v", grants, err)
	}
}

func TestWebPermissionLinkApprovalPersistsForExactURL(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	const approved = "https://example.com/docs/install"
	check := func(b *webaccess.Broker, chat, target string) <-chan error {
		done := make(chan error, 1)
		go func() {
			done <- webaccess.Check(webaccess.WithPolicy(ctx, "ask-new-links", b.Approver(chat)), webaccess.Request{URL: target})
		}()
		return done
	}
	var broker webaccess.Broker
	done := check(&broker, "original", approved)
	pending := waitForWebApproval(t, &broker, "original")
	parallel := check(&broker, "parallel", approved)
	waitForWebApproval(t, &broker, "parallel")
	if pending.URL != approved || !pending.Reusable {
		t.Fatalf("expected URL approval, got %+v", pending.Request)
	}
	if err := broker.Decide("original", pending.ID, "link", ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := <-parallel; err != nil {
		t.Fatalf("concurrent request for approved URL: %v", err)
	}
	var restarted webaccess.Broker
	if err := <-check(&restarted, "another", approved); err != nil {
		t.Fatalf("saved URL required approval again: %v", err)
	}
	done = check(&restarted, "another", "https://example.com/docs/update")
	pending = waitForWebApproval(t, &restarted, "another")
	if err := restarted.Decide("another", pending.ID, "deny", ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Fatal("approval for install URL also allowed update URL")
	}
}

func waitForWebApproval(t *testing.T, b *webaccess.Broker, chat string) webaccess.Pending {
	t.Helper()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	poll := time.NewTicker(5 * time.Millisecond)
	defer poll.Stop()
	for {
		if pending := b.Pending(chat); len(pending) > 0 {
			return pending[0]
		}
		select {
		case <-poll.C:
		case <-timer.C:
			t.Fatal("no pending web request")
		}
	}
}

func TestWebPermissionConcurrentBrokersPreserveGrants(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	const count = 8
	brokers := make([]webaccess.Broker, count)
	pending := make([]webaccess.Pending, count)
	checked := make(chan error, count)
	for i := range brokers {
		broker := &brokers[i]
		target := fmt.Sprintf("https://example.test/permission/%d", i)
		go func() {
			checked <- webaccess.Check(webaccess.WithPolicy(ctx, "ask-new-links", broker.Approver("chat")),
				webaccess.Request{URL: target})
		}()
		pending[i] = waitForWebApproval(t, broker, "chat")
	}
	start := make(chan struct{})
	decided := make(chan error, count)
	for i := range brokers {
		go func() {
			<-start
			decided <- brokers[i].Decide("chat", pending[i].ID, "link", "")
		}()
	}
	close(start)
	for range brokers {
		if err := <-decided; err != nil {
			t.Fatal(err)
		}
		if err := <-checked; err != nil {
			t.Fatal(err)
		}
	}
	grants, err := brokers[0].Grants()
	if err != nil || len(grants) != count {
		t.Fatalf("want %d saved grants, got %+v: %v", count, grants, err)
	}
}

func TestWebPermissionDaemonChatApproval(t *testing.T) {
	var visits, calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		visits.Add(1)
		fmt.Fprint(w, "Approved page content")
	}))
	defer target.Close()
	first := surfaceAnthropicToolSSE("fetchWeb", "web-fetch", map[string]any{
		"url":    target.URL + "/docs/start",
		"intent": "read the requested documentation",
	})
	second := surfaceAnthropicFinalSSE("done")
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if calls.Add(1) == 1 {
			_, _ = io.WriteString(w, first)
			return
		}
		_, _ = io.WriteString(w, second)
	}))
	defer provider.Close()

	daemon, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	cfg := fmt.Sprintf(`[current]
provider = "test"
model = "claude-test"

[providers.test]
base_url = %q
api_key = "test"
api_protocol = "anthropic"
`, provider.URL)
	if err := os.WriteFile(filepath.Join(os.Getenv("SOLOMON_HOME"), "config.toml"), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}

	var project struct{ Project struct{ ID string } }
	projects := daemon.URL + "/__solomon/projects"
	decodeServerTestJSON(t, postJSONForServerTest(t, projects, map[string]string{"path": t.TempDir()}), &project)
	var chat struct{ ID string }
	decodeServerTestJSON(t, postJSONForServerTest(t, projects+"/"+project.Project.ID+"/chats", map[string]string{"title": "Web permission"}), &chat)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 20 * time.Second}
	messages, err := http.NewRequestWithContext(ctx, http.MethodPost, projects+"/"+project.Project.ID+"/chats/"+chat.ID+"/messages", bytes.NewBufferString(`{"content":"Fetch the documentation","webAccess":"ask-new-links","mode":"chat"}`))
	if err != nil {
		t.Fatal(err)
	}
	messages.Header.Set("Content-Type", "application/json")
	stream, err := client.Do(messages)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	if stream.StatusCode != http.StatusOK {
		t.Fatalf("send status %d", stream.StatusCode)
	}
	type streamResult struct {
		body []byte
		err  error
	}
	completed := make(chan streamResult, 1)
	go func() {
		body, err := io.ReadAll(stream.Body)
		completed <- streamResult{body: body, err: err}
	}()
	approvals := daemon.URL + "/__solomon/web-access/pending?" + url.Values{"project": {project.Project.ID}, "chat": {chat.ID}}.Encode()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	var pending []webaccess.Pending
	for len(pending) == 0 {
		r, err := client.Get(approvals)
		if err != nil {
			t.Fatal(err)
		}
		decodeServerTestJSON(t, r, &pending)
		if len(pending) > 0 {
			break
		}
		select {
		case <-ticker.C:
		case result := <-completed:
			t.Fatalf("chat stream ended before approval, provider calls=%d, error=%v\n%s", calls.Load(), result.err, result.body)
		case <-ctx.Done():
			t.Fatalf("daemon did not publish an approval request, provider calls=%d", calls.Load())
		}
	}
	if visits.Load() != 0 || pending[0].URL != target.URL+"/docs/start" || pending[0].Mode != "ask-new-links" {
		t.Fatalf("approval before request = %+v, visits=%d", pending, visits.Load())
	}
	if waiting := chatsAwaitingInputForTest(t, client, daemon.URL); !slices.Equal(waiting, []string{project.Project.ID + "/" + chat.ID}) {
		t.Fatalf("chats awaiting input = %v, want %s", waiting, chat.ID)
	}
	payload, err := json.Marshal(map[string]string{"id": pending[0].ID, "action": "link"})
	if err != nil {
		t.Fatal(err)
	}
	approve, err := http.NewRequestWithContext(ctx, http.MethodPost, approvals, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	approve.Header.Set("Content-Type", "application/json")
	approve.Header.Set("Authorization", "Bearer invalid")
	refused, err := client.Do(approve)
	if err != nil {
		t.Fatal(err)
	}
	refused.Body.Close()
	if refused.StatusCode != http.StatusForbidden || visits.Load() != 0 {
		t.Fatalf("invalid client authorization returned %d and %d visits", refused.StatusCode, visits.Load())
	}
	tokenPath := filepath.Join(os.Getenv("SOLOMON_HOME"), "run", "server", "web-approval-token")
	token, err := os.ReadFile(tokenPath)
	if err != nil {
		t.Fatal(err)
	}
	approve, err = http.NewRequestWithContext(ctx, http.MethodPost, approvals, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	approve.Header.Set("Content-Type", "application/json")
	approve.Header.Set("Authorization", "Bearer "+string(token))
	approved, err := client.Do(approve)
	if err != nil {
		t.Fatal(err)
	}
	approved.Body.Close()
	if approved.StatusCode != http.StatusNoContent {
		t.Fatalf("approval status %d", approved.StatusCode)
	}
	if result := <-completed; result.err != nil {
		t.Fatalf("read chat stream: %v\n%s", result.err, result.body)
	}
	if visits.Load() != 1 {
		t.Fatalf("approved page visits = %d", visits.Load())
	}
	if waiting := chatsAwaitingInputForTest(t, client, daemon.URL); len(waiting) != 0 {
		t.Fatalf("chats still awaiting input = %v", waiting)
	}
}

func TestSearchApprovesInitialAndRedirectEndpoints(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/instance/search" {
			if r.URL.Query().Get("q") != "private" {
				t.Error("the upstream search lost its query")
			}
			http.Redirect(w, r, "/results?token=private", http.StatusFound)
			return
		}
		if r.URL.Query().Get("token") != "private" {
			t.Error("the upstream request lost its query parameters")
		}
		fmt.Fprint(w, `{"results":[{"title":"Fixture","url":"https://example.test/result"}]}`)
	}))
	defer server.Close()
	var urls []string
	ctx := webaccess.WithPolicy(context.Background(), "ask-new-links", func(_ context.Context, req webaccess.Request, _ string) error {
		if !req.Reusable || len(req.Sections) == 0 {
			t.Errorf("search endpoint cannot be approved permanently: %+v", req)
		}
		urls = append(urls, req.URL)
		return nil
	})
	response, err := search.Run(ctx, "searxng", search.Request{
		Query: "private", Extras: map[string]any{"baseURL": server.URL + "/instance"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Hits) != 1 || response.Hits[0].URL != "https://example.test/result" {
		t.Fatalf("unexpected search results: %+v", response.Hits)
	}
	if want := []string{server.URL + "/instance/search", server.URL + "/results"}; !reflect.DeepEqual(urls, want) {
		t.Fatalf("approval URLs = %v, want %v", urls, want)
	}
}
