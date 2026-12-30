package test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon/console"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secureinput"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

const requestedSecret = "hunter2-swordfish"

func newSecretForTest(t *testing.T, value string) *secureinput.Secret {
	t.Helper()
	secret, err := secureinput.New([]byte(value))
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

func TestSecretReferencesBelongToTheirChatAndExpire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var store secretrequest.Store
		secret := newSecretForTest(t, requestedSecret)
		memory := secret.Reveal()
		reference := store.Put("chat", secret, time.Hour)
		read := func(chat string) (value string, err error) {
			err = store.Use(chat, reference, func(data []byte) error { value = string(data); return nil })
			return value, err
		}
		if value, err := read("chat"); err != nil || value != requestedSecret {
			t.Fatalf("own chat = %q, %v", value, err)
		}
		if value, err := read("other"); !errors.Is(err, secretrequest.ErrUnknown) || value != "" {
			t.Fatalf("other chat = %q, %v", value, err)
		}
		store.Rename("chat", "renamed")
		if value, err := read("renamed"); err != nil || value != requestedSecret {
			t.Fatalf("renamed chat = %q, %v", value, err)
		}
		time.Sleep(time.Hour)
		synctest.Wait()
		if _, err := read("renamed"); !errors.Is(err, secretrequest.ErrUnknown) || !bytes.Equal(memory, make([]byte, len(memory))) {
			t.Fatalf("after the expiry: %v, memory %q", err, memory)
		}
		reference = store.Put("chat", newSecretForTest(t, requestedSecret), time.Hour)
		store.Forget("chat")
		if _, err := read("chat"); !errors.Is(err, secretrequest.ErrUnknown) {
			t.Fatalf("forgotten chat: %v", err)
		}
	})
}

func TestSecretBrokerSettlesEachRequestOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var broker secretrequest.Broker
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		request, err := secretrequest.New("Password\x1b[2J for root", "Log in")
		if err != nil || request.Label != "Password[2J for root" {
			t.Fatalf("request = %+v, %v", request, err)
		}
		type answer struct {
			secret *secureinput.Secret
			err    error
		}
		done := make(chan answer, 1)
		start := func() string {
			go func() {
				secret, err := broker.Asker("chat")(ctx, request)
				done <- answer{secret, err}
			}()
			synctest.Wait()
			pending := broker.Pending("chat")
			if len(pending) != 1 || len(broker.PendingChats()) != 1 {
				t.Fatalf("pending = %+v", pending)
			}
			return pending[0].ID
		}
		id := start()
		if err := broker.Answer("other", id, newSecretForTest(t, "x")); !errors.Is(err, secretrequest.ErrNotPending) {
			t.Fatalf("another chat answered: %v", err)
		}
		if err := broker.Answer("chat", id, newSecretForTest(t, requestedSecret)); err != nil {
			t.Fatal(err)
		}
		if got := <-done; got.err != nil || string(got.secret.Reveal()) != requestedSecret {
			t.Fatalf("answer = %v, %v", got.secret, got.err)
		}
		if err := broker.Answer("chat", id, nil); !errors.Is(err, secretrequest.ErrNotPending) {
			t.Fatalf("second answer: %v", err)
		}
		id = start()
		if err := broker.Answer("chat", id, nil); err != nil {
			t.Fatal(err)
		}
		if got := <-done; !errors.Is(got.err, secretrequest.ErrDeclined) {
			t.Fatalf("declined = %v", got.err)
		}
		start()
		cancel()
		if got := <-done; !errors.Is(got.err, context.Canceled) || len(broker.Pending("chat")) != 0 || len(broker.PendingChats()) != 0 {
			t.Fatalf("cancelled = %v, pending %v", got.err, broker.Pending("chat"))
		}
	})
}

func TestRequestSecretNeedsASurface(t *testing.T) {
	rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
	env := rt.ToolEnvForTest()
	env.AllowDeferredTools = true
	call := func(label string) error {
		raw, _ := json.Marshal(map[string]string{"label": label, "intent": "Log in"})
		_, err := agenttools.Exec(t.Context(), env, "agent", tooling.Invocation{Name: "requestSecret", Args: raw})
		return err
	}
	if err := call("Password"); !errors.Is(err, secretrequest.ErrNoSurface) {
		t.Fatalf("error = %v", err)
	}
	if err := call(strings.Repeat("a", 200)); err == nil || errors.Is(err, secretrequest.ErrNoSurface) {
		t.Fatalf("long label: %v", err)
	}
}

type secretProvider struct {
	mu       sync.Mutex
	requests strings.Builder
	result   string
}

func startSecretProvider(t *testing.T) *secretProvider {
	t.Helper()
	provider := &secretProvider{}
	server := httptest.NewServer(provider)
	t.Cleanup(server.Close)
	root := config.EmptyRoot()
	root.Providers = map[string]*config.Provider{"local": {Name: "local", BaseURL: server.URL + "/v1", APIKey: "key"}}
	root.Current = config.Current{Provider: "local", Model: "test-model"}
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	return provider
}

func (p *secretProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/models") {
		io.WriteString(w, `{"data":[{"id":"test-model"}]}`)
		return
	}
	body, _ := io.ReadAll(r.Body)
	var request struct {
		Messages []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(body, &request)
	delta, finish := map[string]any{"role": "assistant", "content": "DONE"}, "stop"
	p.mu.Lock()
	p.requests.Write(body)
	if last := request.Messages[len(request.Messages)-1]; last.Role == "tool" {
		p.result = fmt.Sprint(last.Content)
	} else if strings.Contains(fmt.Sprint(last.Content), "ASK") {
		call := scriptCall("call", "reference, err := sdk.RequestSecret(\"Password for root@server\", \"Restart nginx\")\nfmt.Println(\"reference:\", reference, err)", nil)
		delta = map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "call", "type": "function", "function": map[string]any{"name": call.Name, "arguments": call.Arguments}}}}
		finish = "tool_calls"
	}
	p.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	for _, choice := range []any{map[string]any{"index": 0, "delta": delta}, map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": finish}} {
		data, _ := json.Marshal(map[string]any{"id": "chatcmpl-test", "object": "chat.completion.chunk", "created": 1, "model": "test-model", "choices": []any{choice}})
		fmt.Fprintf(w, "data: %s\n\n", data)
	}
	io.WriteString(w, "data: [DONE]\n\n")
}

func (p *secretProvider) seen() (result, requests string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.result, p.requests.String()
}

func requireSecretNowhere(t *testing.T, directory string) {
	t.Helper()
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err == nil && bytes.Contains(data, []byte(requestedSecret)) {
			t.Errorf("%s contains the secret", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDaemonAsksTheInterfaceForASecret(t *testing.T) {
	state, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	provider := startSecretProvider(t)
	var project struct{ Project struct{ ID string } }
	projects := state.URL + "/__solomon/projects"
	decodeServerTestJSON(t, postJSONForServerTest(t, projects, map[string]string{"path": t.TempDir()}), &project)
	var chat struct{ ID string }
	decodeServerTestJSON(t, postJSONForServerTest(t, projects+"/"+project.Project.ID+"/chats", map[string]string{"title": "Secret request"}), &chat)
	stream := postJSONForServerTest(t, projects+"/"+project.Project.ID+"/chats/"+chat.ID+"/messages", map[string]string{"content": "ASK for it", "mode": "agent"})
	defer stream.Body.Close()
	events := make(chan string, 1)
	go func() {
		body, _ := io.ReadAll(stream.Body)
		events <- string(body)
	}()

	requests := state.URL + "/__solomon/secret-requests?" + url.Values{"project": {project.Project.ID}, "chat": {chat.ID}}.Encode()
	client := &http.Client{Timeout: 20 * time.Second}
	var pending []secretrequest.Pending
	for ticker, deadline := time.NewTicker(10*time.Millisecond), time.After(30*time.Second); len(pending) == 0; {
		select {
		case <-ticker.C:
			response, err := client.Get(requests)
			if err != nil {
				t.Fatal(err)
			}
			decodeServerTestJSON(t, response, &pending)
		case body := <-events:
			t.Fatalf("the turn ended before the request: %s", body)
		case <-deadline:
			t.Fatal("no secret request")
		}
	}
	if pending[0].Label != "Password for root@server" || pending[0].Reason != "Restart nginx" || pending[0].Background {
		t.Fatalf("request = %+v", pending[0])
	}
	if waiting := chatsAwaitingInputForTest(t, client, state.URL); len(waiting) != 1 || waiting[0] != project.Project.ID+"/"+chat.ID {
		t.Fatalf("waiting chats = %v", waiting)
	}
	token, err := os.ReadFile(filepath.Join(os.Getenv("SOLOMON_HOME"), "run", "server", "web-approval-token"))
	if err != nil {
		t.Fatal(err)
	}
	for credentials, want := range map[string]int{string(token): http.StatusBadRequest, "wrong": http.StatusForbidden} {
		request, err := http.NewRequest(http.MethodPost, requests, strings.NewReader(`{"id":"any","value":""}`))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+credentials)
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != want {
			t.Fatalf("terminal client: status %d, want %d", response.StatusCode, want)
		}
	}
	answer := func(origin string, body map[string]any) int {
		t.Helper()
		raw, _ := json.Marshal(body)
		request, err := http.NewRequest(http.MethodPost, requests, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if text, _ := io.ReadAll(response.Body); strings.Contains(string(text), requestedSecret) {
			t.Fatalf("the answer echoes the secret: %s", text)
		}
		return response.StatusCode
	}
	id := pending[0].ID
	for _, origin := range []string{"", "https://evil.example"} {
		if status := answer(origin, map[string]any{"id": id, "value": requestedSecret}); status != http.StatusForbidden {
			t.Fatalf("origin %q: status %d", origin, status)
		}
	}
	for _, value := range []string{"", requestedSecret + "\nsecond line"} {
		if status := answer(state.URL, map[string]any{"id": id, "value": value}); status != http.StatusBadRequest {
			t.Fatalf("value %q: status %d", value, status)
		}
	}
	if status := answer(state.URL, map[string]any{"id": id, "value": requestedSecret}); status != http.StatusNoContent {
		t.Fatalf("answer: status %d", status)
	}
	if status := answer(state.URL, map[string]any{"id": id, "value": requestedSecret}); status != http.StatusConflict {
		t.Fatalf("second answer: status %d", status)
	}
	body := <-events
	result, sent := provider.seen()
	_, rest, found := strings.Cut(result, "secret-")
	if !found || strings.Contains(body+sent, requestedSecret) {
		t.Fatalf("tool result = %s", result)
	}
	reference := "secret-" + rest[:26]
	var value string
	if err := secretrequest.Held.Use(project.Project.ID+"\x00"+chat.ID, reference, func(data []byte) error { value = string(data); return nil }); err != nil || value != requestedSecret {
		t.Fatalf("held secret = %q, %v", value, err)
	}
	requireSecretNowhere(t, os.Getenv("SOLOMON_HOME"))
}

func TestTerminalPromptGivesASecretToTheDaemon(t *testing.T) {
	state, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	provider := startSecretProvider(t)
	daemon.SetForTest(state.URL)
	t.Cleanup(func() { daemon.SetForTest("") })
	directory := t.TempDir()
	run := func(secrets bool, ask secretrequest.Asker) string {
		t.Helper()
		var out bytes.Buffer
		if err := console.Run(t.Context(), console.Request{
			Command: console.CommandExec, Directory: directory,
			Exec: &console.Exec{Prompt: "ASK for it", Ephemeral: true, Interactive: true, Secrets: secrets},
		}, console.Terminal{In: strings.NewReader(""), Out: &out, Secret: ask}); err != nil {
			t.Fatal(err)
		}
		result, sent := provider.seen()
		if strings.Contains(out.String()+sent, requestedSecret) {
			t.Fatalf("the secret left the terminal: %s", out.String())
		}
		return result
	}
	var asked secretrequest.Request
	if result := run(true, func(_ context.Context, request secretrequest.Request) (*secureinput.Secret, error) {
		asked = request
		return secureinput.New([]byte(requestedSecret))
	}); !strings.Contains(result, "secret-") || asked.Label != "Password for root@server" || asked.Reason != "Restart nginx" {
		t.Fatalf("given: %s, %+v", result, asked)
	}
	for want, err := range map[string]error{"declined": secretrequest.ErrDeclined, "interactive terminal": secureinput.ErrNoTerminal} {
		if result := run(true, func(context.Context, secretrequest.Request) (*secureinput.Secret, error) { return nil, err }); !strings.Contains(result, want) || strings.Contains(result, "secret-") {
			t.Fatalf("%v: %s", err, result)
		}
	}
	if result := run(false, nil); !strings.Contains(result, "no interface") {
		t.Fatalf("old client: %s", result)
	}
	requireSecretNowhere(t, os.Getenv("SOLOMON_HOME"))
}
