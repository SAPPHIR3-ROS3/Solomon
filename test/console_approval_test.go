package test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon/console"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestTerminalPromptsAnswerApprovalsOfTheDaemon(t *testing.T) {
	var hits atomic.Int32
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		io.WriteString(w, "ENDPOINT_BODY")
	}))
	defer endpoint.Close()
	var mu sync.Mutex
	var toolResult string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			io.WriteString(w, `{"data":[{"id":"test-model"}]}`)
			return
		}
		var request struct {
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		delta, finish := map[string]any{"role": "assistant", "content": "DONE"}, "stop"
		if last := request.Messages[len(request.Messages)-1]; last.Role == "tool" {
			mu.Lock()
			toolResult = fmt.Sprint(last.Content)
			mu.Unlock()
		} else if strings.Contains(fmt.Sprint(last.Content), "CALL") {
			source := "package main\nimport(\"fmt\";\"sdk\")\nfunc main(){ r,err:=sdk.HTTPRequest(sdk.HTTPRequestOptions{URL:" +
				strconv.Quote(endpoint.URL+"/item") + ",Method:\"POST\",Body:\"{}\"},\"Send the item\");fmt.Println(r.Status,string(r.Body),err) }"
			arguments, _ := json.Marshal(map[string]string{"source": source, "intent": "Send the item"})
			delta = map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "call", "type": "function", "function": map[string]any{"name": "orchestrate", "arguments": string(arguments)}}}}
			finish = "tool_calls"
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, choice := range []any{map[string]any{"index": 0, "delta": delta}, map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": finish}} {
			data, _ := json.Marshal(map[string]any{"id": "chatcmpl-test", "object": "chat.completion.chunk", "created": 1, "model": "test-model", "choices": []any{choice}})
			fmt.Fprintf(w, "data: %s\n\n", data)
		}
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer provider.Close()
	state, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	root := config.EmptyRoot()
	root.Providers = map[string]*config.Provider{"local": {Name: "local", BaseURL: provider.URL + "/v1", APIKey: "key"}}
	root.Current = config.Current{Provider: "local", Model: "test-model"}
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	daemon.SetForTest(state.URL)
	t.Cleanup(func() { daemon.SetForTest("") })
	directory := t.TempDir()
	run := func(ctx context.Context, in io.Reader) (string, error) {
		var out bytes.Buffer
		err := console.Run(ctx, console.Request{
			Command: console.CommandExec, Directory: directory,
			Exec: &console.Exec{Prompt: "CALL the endpoint", Ephemeral: true, Interactive: true},
		}, console.Terminal{In: in, Out: &out})
		mu.Lock()
		defer mu.Unlock()
		return out.String() + "\n" + toolResult, err
	}

	if output, err := run(t.Context(), strings.NewReader("no\n")); err != nil || hits.Load() != 0 || !strings.Contains(output, "Send the item") || !strings.Contains(output, "denied") {
		t.Fatalf("denied: %v, %d hits, %s", err, hits.Load(), output)
	}
	if output, err := run(t.Context(), strings.NewReader("yes\n")); err != nil || hits.Load() != 1 || !strings.Contains(output, "ENDPOINT_BODY") {
		t.Fatalf("allowed: %v, %d hits, %s", err, hits.Load(), output)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	silent, typing := io.Pipe()
	defer typing.Close()
	if _, err := run(ctx, silent); err != nil && !errors.Is(err, console.ErrInterrupted) {
		t.Fatalf("interrupted: %v", err)
	}
}
