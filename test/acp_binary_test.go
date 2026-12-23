package test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var acpBuild struct {
	sync.Once
	dir, binary string
	err         error
}

func acpBinary(t *testing.T) string {
	t.Helper()
	acpBuild.Do(func() {
		if acpBuild.dir, acpBuild.err = os.MkdirTemp("", "solomon-acp-test-"); acpBuild.err != nil {
			return
		}
		acpBuild.binary = filepath.Join(acpBuild.dir, "solomon")
		if runtime.GOOS == "windows" {
			acpBuild.binary += ".exe"
		}
		build := exec.Command("go", "build", "-o", acpBuild.binary, "./cmd/solomon")
		build.Dir = ".."
		if out, err := build.CombinedOutput(); err != nil {
			acpBuild.err = fmt.Errorf("build: %w\n%s", err, out)
		}
	})
	if acpBuild.err != nil {
		t.Fatal(acpBuild.err)
	}
	return acpBuild.binary
}

func TestACPBinaryProviderAndRestore(t *testing.T) {
	binary := acpBinary(t)
	var mu sync.Mutex
	var requests []map[string]any
	var httpHits atomic.Int32
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpHits.Add(1)
		if r.Method == http.MethodGet && r.URL.Path == "/health" {
			fmt.Fprint(w, "health fixture")
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/speech" {
			t.Errorf("unexpected API request: %s %s", r.Method, r.URL.Path)
		}
		http.Error(w, "speech fixture unavailable", http.StatusNotImplemented)
	}))
	defer endpoint.Close()
	home, cwd := t.TempDir(), t.TempDir()
	privateFile := filepath.Join(home, "private-check.txt")
	if err := os.WriteFile(privateFile, []byte("private fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, "permitted.txt"), []byte("workspace fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	sandboxCommand := "if ((Get-Content -LiteralPath 'permitted.txt') -ne 'workspace fixture') { exit 24 }; $null = Get-Content -LiteralPath '" + strings.ReplaceAll(privateFile, "'", "''") +
		"' -ErrorAction SilentlyContinue -ErrorVariable readError; if (!$readError) { exit 23 }; Write-Output 'ACP_SANDBOX_OK'"
	sandboxSource := "package main\nimport (\"fmt\"; \"sdk\")\nfunc main(){ for i := 0; i < 4; i++ { out, err := sdk.ShellWithPaths(" +
		strconv.Quote(sandboxCommand) + ", \"Verify the Windows sandbox\", []string{\"permitted.txt\"}, 10); if err != nil { fmt.Println(err); return }; fmt.Print(out); fmt.Printf(\"ACP_BATCH_DONE %d\\n\", i) } }"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			io.WriteString(w, `{"object":"list","data":[{"id":"test-model","object":"model"},{"id":"second-model","object":"model"},{"id":"limited-model","supported_reasoning_levels":["low","high"]}]}`)
			return
		}
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			http.Error(w, "bad request", 400)
			return
		}
		mu.Lock()
		requests = append(requests, req)
		mu.Unlock()
		messages, _ := req["messages"].([]any)
		toolResult := false
		needTool := false
		sandboxCheck := false
		sandboxResult := false
		httpProbe := ""
		httpResult := map[string]string{}
		for _, raw := range messages {
			m := raw.(map[string]any)
			if m["role"] == "tool" {
				toolResult = true
				id, _ := m["tool_call_id"].(string)
				if strings.HasPrefix(id, "check-http-") {
					httpResult[id] = fmt.Sprint(m["content"])
				}
				if m["tool_call_id"] == "sandbox-tool" {
					sandboxResult = true
					if !strings.Contains(fmt.Sprint(m["content"]), "ACP_SANDBOX_OK") {
						t.Errorf("sandbox shell did not succeed: %v", m["content"])
					}
				}
			}
			if m["role"] == "user" {
				text := fmt.Sprint(m["content"])
				needTool = strings.Contains(text, "USE_TOOL")
				sandboxCheck = strings.Contains(text, "SANDBOX_CHECK")
				httpProbe = ""
				if strings.HasPrefix(text, "ACP_HTTP_") {
					httpProbe = strings.TrimPrefix(text, "ACP_HTTP_")
				}
			}
		}
		delta := map[string]any{"role": "assistant", "content": "ACP_OK"}
		finish := "stop"
		if httpProbe != "" {
			callID := "check-http-" + httpProbe
			if _, processed := httpResult[callID]; !processed {
				target := endpoint.URL + "/speech?case=" + httpProbe
				if httpProbe == "repeat" {
					target = endpoint.URL + "/speech?case=allow"
				}
				source := "package main\nimport(\"fmt\";\"sdk\")\nfunc main(){ r,err:=sdk.HTTPRequest(sdk.HTTPRequestOptions{URL:" +
					strconv.Quote(target) + ",Method:\"POST\",Body:\"{}\"},\"Test Speech API permission\");fmt.Println(r.Status,string(r.Body),err) }"
				if httpProbe == "shell" {
					command := "solomon web-request '" + endpoint.URL + "/health?case=shell'"
					source = "package main\nimport(\"fmt\";\"sdk\")\nfunc main(){ out,err:=sdk.ShellWithTimeout(" +
						strconv.Quote(command) + ",\"Test sandbox web-request\",10);fmt.Println(out,err) }"
				}
				args, _ := json.Marshal(map[string]string{"source": source, "intent": "Test Speech API permission"})
				delta = map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": callID, "type": "function", "function": map[string]any{"name": "orchestrate", "arguments": string(args)}}}}
				finish = "tool_calls"
			}
		} else if sandboxCheck && !sandboxResult {
			args, _ := json.Marshal(map[string]string{"source": sandboxSource, "intent": "Verify the Windows sandbox"})
			delta = map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "sandbox-tool", "type": "function", "function": map[string]any{"name": "orchestrate", "arguments": string(args)}}}}
			finish = "tool_calls"
		} else if needTool && !toolResult {
			delta = map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "tool-1", "type": "function", "function": map[string]any{"name": "searchTools", "arguments": `{"query":"readFile","intent":"Find the file reading tool"}`}}}}
			finish = "tool_calls"
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, choice := range []any{map[string]any{"index": 0, "delta": delta, "finish_reason": nil}, map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": finish}} {
			data, _ := json.Marshal(map[string]any{"id": "chatcmpl-test", "object": "chat.completion.chunk", "created": 1, "model": "test-model", "choices": []any{choice}})
			fmt.Fprintf(w, "data: %s\n\n", data)
		}
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer provider.Close()
	if err := os.WriteFile(filepath.Join(home, "mcp.json"), []byte(`{"mcpServers":{}}`), 0600); err != nil {
		t.Fatal(err)
	}

	launch := func() *acpClient {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		cmd := exec.CommandContext(ctx, binary, "acp")
		cmd.Env = append(os.Environ(), "SOLOMON_HOME="+home, "SOLOMON_MCP_CONFIG="+filepath.Join(home, "mcp.json"), "OPENAI_BASE_URL="+provider.URL+"/v1", "OPENAI_API_KEY=test-key", "MODEL_ID=test-model")
		return startACPProcess(t, cmd, cancel)
	}
	c := launch()
	c.init(t)
	session := c.call(t, "session/new", map[string]any{"cwd": cwd, "mcpServers": []any{}})
	id := session["sessionId"].(string)
	for _, raw := range session["configOptions"].([]any) {
		option := raw.(map[string]any)
		if option["id"] != "reasoning" {
			continue
		}
		choices := option["options"].([]any)
		if len(choices) != 6 || strings.Contains(fmt.Sprint(choices), "default") {
			t.Fatalf("unexpected reasoning choices: %v", choices)
		}
		if option["currentValue"] != "medium" {
			t.Fatalf("unexpected initial reasoning: %v", option)
		}
	}
	if !strings.Contains(fmt.Sprint(session["configOptions"]), "ci-env/second-model") || !strings.Contains(fmt.Sprint(session["models"]), "ci-env/second-model") {
		t.Fatalf("provider model catalogue missing from session response: %v", session)
	}
	limited := c.call(t, "session/set_model", map[string]any{"sessionId": id, "modelId": "ci-env/limited-model"})
	for _, raw := range limited["configOptions"].([]any) {
		option := raw.(map[string]any)
		if option["id"] == "reasoning" {
			if len(option["options"].([]any)) != 2 {
				t.Fatalf("wrong limited levels: %v", option)
			}
		}
	}
	rejected, _ := c.wait(t, c.request(t, "session/set_config_option", map[string]any{"sessionId": id, "configId": "reasoning", "value": "max"}))
	if rejected["error"] == nil {
		t.Fatal("unsupported reasoning accepted")
	}
	c.call(t, "session/set_model", map[string]any{"sessionId": id, "modelId": "ci-env/test-model"})
	promptID := c.request(t, "session/prompt", promptParams(id, "USE_TOOL"))
	seenTool, seenText := false, false
	var toolUpdates []any
	for {
		m := c.next(t)
		if m["method"] == "session/request_permission" {
			t.Fatal("unexpected permission request")
		}
		if m["method"] == "session/update" {
			u := m["params"].(map[string]any)["update"].(map[string]any)
			if u["sessionUpdate"] == "tool_call_update" {
				toolUpdates = append(toolUpdates, u)
			}
			if u["sessionUpdate"] == "tool_call_update" && u["status"] == "completed" {
				seenTool = true
			}
			if u["sessionUpdate"] == "agent_message_chunk" {
				seenText = true
			}
		}
		if m["id"] == float64(promptID) {
			if m["error"] != nil {
				t.Fatalf("prompt failed: %v", m)
			}
			break
		}
	}
	if !seenTool || !seenText {
		t.Fatalf("incomplete tool conversation: tool=%v text=%v toolUpdates=%v", seenTool, seenText, toolUpdates)
	}
	if runtime.GOOS == "windows" {
		c.call(t, "session/prompt", promptParams(id, "SANDBOX_CHECK"))
		mu.Lock()
		result := fmt.Sprint(requests[len(requests)-1]["messages"])
		mu.Unlock()
		if !strings.Contains(result, "ACP_BATCH_DONE 3") {
			t.Fatal("ACP prompt did not receive all four sandbox shell results")
		}
	}
	actions := []string{"allow", "repeat", "deny", "invalid", "cancel"}
	expectedHits := int32(2)
	if runtime.GOOS == "windows" {
		actions = append(actions, "shell")
		expectedHits++
	}
	var savedLink bool
	for _, action := range actions {
		promptID := c.request(t, "session/prompt", promptParams(id, "ACP_HTTP_"+action))
		seenPermission := false
		for {
			message := c.next(t)
			if message["method"] == "session/request_permission" {
				if seenPermission {
					t.Fatal("duplicate HTTP permission request")
				}
				if action == "repeat" && savedLink {
					t.Fatal("ACP asked again for a saved Web link")
				}
				p := message["params"].(map[string]any)
				target := endpoint.URL + "/speech?case=" + action
				if action == "shell" {
					target = endpoint.URL + "/health?case=shell"
				} else if action == "repeat" {
					target = endpoint.URL + "/speech?case=allow"
				}
				if p["sessionId"] != id || !strings.Contains(fmt.Sprint(p["toolCall"]), target) {
					t.Fatalf("wrong ACP permission request: %v", p)
				}
				option := "deny"
				if action == "allow" || action == "repeat" || action == "shell" {
					option = p["options"].([]any)[0].(map[string]any)["optionId"].(string)
					if action == "allow" {
						savedLink = option == "link"
					}
				} else if action == "invalid" {
					option = "unrecognized-option"
				}
				outcome := map[string]any{"outcome": "selected", "optionId": option}
				if action == "cancel" {
					c.send(t, map[string]any{"jsonrpc": "2.0", "method": "session/cancel", "params": map[string]any{"sessionId": id}})
					outcome = map[string]any{"outcome": "cancelled"}
				}
				c.send(t, map[string]any{"jsonrpc": "2.0", "id": message["id"], "result": map[string]any{"outcome": outcome}})
				seenPermission = true
			}
			if message["id"] == float64(promptID) {
				if message["error"] != nil || (!seenPermission && !(action == "repeat" && savedLink)) {
					mu.Lock()
					conversation := fmt.Sprint(requests[len(requests)-1]["messages"])
					mu.Unlock()
					t.Fatalf("HTTP %s permission flow did not finish: %v; last provider input: %s", action, message, conversation[max(0, len(conversation)-1000):])
				}
				if action == "cancel" && message["result"].(map[string]any)["stopReason"] != "cancelled" {
					t.Fatalf("ACP permission cancellation was ignored: %v", message)
				}
				break
			}
		}
		if action == "cancel" {
			continue
		}
		mu.Lock()
		result := fmt.Sprint(requests[len(requests)-1]["messages"])
		mu.Unlock()
		expected := "501 speech fixture unavailable"
		switch action {
		case "deny":
			expected = "web request denied"
		case "invalid":
			expected = "unknown permission option"
		case "shell":
			expected = "health fixture"
		}
		if !strings.Contains(result, expected) {
			t.Fatalf("ACP HTTP %s should report %q", action, expected)
		}
	}
	if hits := httpHits.Load(); hits != expectedHits {
		t.Fatalf("want %d approved HTTP requests, got %d", expectedHits, hits)
	}
	c.call(t, "session/set_config_option", map[string]any{"sessionId": id, "configId": "reasoning", "value": "low"})
	c.call(t, "session/set_model", map[string]any{"sessionId": id, "modelId": "ci-env/second-model"})
	c.call(t, "session/set_config_option", map[string]any{"sessionId": id, "configId": "reasoning", "value": "high"})
	restored := c.call(t, "session/set_model", map[string]any{"sessionId": id, "modelId": "ci-env/test-model"})
	if !strings.Contains(fmt.Sprint(restored), "currentValue:low") {
		t.Fatalf("model-specific reasoning not restored: %v", restored)
	}
	c.call(t, "session/set_model", map[string]any{"sessionId": id, "modelId": "ci-env/second-model"})
	c.call(t, "session/set_config_option", map[string]any{"sessionId": id, "configId": "reasoning", "value": "default"})
	c.call(t, "session/set_model", map[string]any{"sessionId": id, "modelId": "ci-env/test-model"})
	restored = c.call(t, "session/set_model", map[string]any{"sessionId": id, "modelId": "ci-env/second-model"})
	if !strings.Contains(fmt.Sprint(restored), "currentValue:medium") {
		t.Fatal("unset reasoning did not resolve to medium")
	}
	c.call(t, "session/set_model", map[string]any{"sessionId": id, "modelId": "ci-env/test-model"})
	c.stop(t)
	c = launch()
	c.init(t)
	result := c.call(t, "session/resume", map[string]any{"sessionId": id, "cwd": cwd, "mcpServers": []any{}})
	if !strings.Contains(fmt.Sprint(result), "currentValue:low") {
		t.Fatalf("session config not restored: %v", result)
	}
	c.call(t, "session/prompt", map[string]any{"sessionId": id, "prompt": []any{
		map[string]any{"type": "text", "text": "Remember the preceding tool result."},
		map[string]any{"type": "image", "mimeType": "image/png", "data": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII="},
		map[string]any{"type": "resource", "resource": map[string]any{"uri": "file:///embedded.txt", "text": "embedded payload"}},
	}})
	mu.Lock()
	defer mu.Unlock()
	last := fmt.Sprint(requests[len(requests)-1]["messages"])
	if !strings.Contains(last, "image_url") || !strings.Contains(last, "embedded payload") {
		t.Fatal("multimodal content was not forwarded to the provider")
	}
	if !strings.Contains(last, "role:tool") || !strings.Contains(last, "tool_call_id:tool-1") {
		t.Fatal("tool result lost across process restart")
	}
}

func startACPProcess(t *testing.T, cmd *exec.Cmd, cancel context.CancelFunc) *acpClient {
	t.Helper()
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pin, pw := io.Pipe()
	pr, pout := io.Pipe()
	c := &acpClient{input: pw, output: pr, messages: make(chan map[string]any, 100), done: make(chan error, 1), receiveTimeout: 20 * time.Second}
	go func() { io.Copy(in, pin); in.Close() }()
	go func() {
		defer close(c.messages)
		defer pout.Close()
		dec := json.NewDecoder(out)
		for {
			var m map[string]any
			if err := dec.Decode(&m); err != nil {
				if err != io.EOF {
					t.Errorf("invalid protocol output: %v", err)
				}
				break
			}
			c.messages <- m
		}
		err := cmd.Wait()
		if err != nil {
			err = fmt.Errorf("%w: %s", err, stderr.String())
		}
		c.done <- err
		cancel()
	}()
	t.Cleanup(func() { c.stop(t) })
	return c
}
