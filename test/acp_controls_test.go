package test

import (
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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/acp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
)

type planRunner struct{ savedRunner }

func (r *planRunner) PromptContent(_ context.Context, _ []acp.Content, emit func(acp.Update)) error {
	emit(acp.Update{"sessionUpdate": "plan_update", "plan": map[string]any{"type": "items", "planId": "work.md", "entries": []any{
		map[string]any{"content": "First", "priority": "medium", "status": "completed"},
	}}})
	emit(acp.Update{"sessionUpdate": "plan_removed", "planId": "work.md"})
	emit(acp.Update{"sessionUpdate": "current_mode_update", "currentModeId": "chat"})
	emit(acp.Update{"sessionUpdate": "config_option_update", "configOptions": []any{}})
	return nil
}

func sessionUpdates(messages []map[string]any, kind string) []map[string]any {
	var result []map[string]any
	for _, message := range messages {
		params, _ := message["params"].(map[string]any)
		if update, _ := params["update"].(map[string]any); update["sessionUpdate"] == kind {
			result = append(result, update)
		}
	}
	return result
}

func TestACPPlanAndModeUpdates(t *testing.T) {
	factory := func(context.Context, string, []json.RawMessage) (acp.Runner, error) { return &planRunner{}, nil }
	for _, supported := range []bool{false, true} {
		c := startACP(t, "", factory)
		capabilities := map[string]any{}
		if supported {
			capabilities["plan"] = map[string]any{}
		}
		c.call(t, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": capabilities})
		id := c.newSession(t, t.TempDir())
		_, updates := c.wait(t, c.request(t, "session/prompt", promptParams(id, "plan")))
		plain, identified := sessionUpdates(updates, "plan"), sessionUpdates(updates, "plan_update")
		removed := sessionUpdates(updates, "plan_removed")
		if supported && (len(plain) != 0 || len(identified) != 1 || len(removed) != 1) {
			t.Fatalf("identified plan updates missing: %v", updates)
		}
		if !supported && (len(plain) != 2 || len(identified)+len(removed) != 0 || len(plain[0]["entries"].([]any)) != 1 || len(plain[1]["entries"].([]any)) != 0) {
			t.Fatalf("plan updates were not adapted: %v", updates)
		}
		options := sessionUpdates(updates, "config_option_update")
		if len(options) != 1 || options[0]["configOptions"].([]any)[0].(map[string]any)["currentValue"] != "chat" {
			t.Fatalf("mode change was not recorded: %v", options)
		}
	}
}

func TestSaveChangesKeepsSessionSelection(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	saved := config.EmptyRoot()
	saved.Providers = map[string]*config.Provider{"test": {Name: "test"}}
	saved.Current = config.Current{Provider: "test", Model: "global"}
	saved.UserName = "Concurrent"
	before, after := *config.EmptyRoot(), *config.EmptyRoot()
	after.ResponseLanguage = "Italian"
	after.Current = config.Current{Provider: "other", Model: "session"}
	if err := config.SaveChanges(&before, &after); err != nil {
		t.Fatal(err)
	}
	if path, _ := os.Stat(filepath.Join(os.Getenv("SOLOMON_HOME"), "config.toml")); path != nil {
		t.Fatal("created a config file from session settings")
	}
	if err := config.Save(saved); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveChanges(&before, &after); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ResponseLanguage != "Italian" || loaded.Current.Model != "global" || loaded.UserName != "Concurrent" {
		t.Fatalf("unexpected saved settings: %+v", loaded)
	}
}

func TestChatGPTClientKeepsGlobalModel(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	saved := config.EmptyRoot()
	saved.Providers = map[string]*config.Provider{
		"local": {Name: "local", BaseURL: "http://127.0.0.1:1/v1/", APIKey: "key"},
		config.ProviderNameChatGPTSub: {
			Name: config.ProviderNameChatGPTSub, BaseURL: "https://api.openai.com/v1/", AuthKind: config.AuthKindOAuthChatGPT,
			OAuthAccessToken: "token", OAuthRefreshToken: "refresh", OAuthAccountID: "account", OAuthExpiresAt: "2099-01-01T00:00:00Z",
		},
	}
	saved.Current = config.Current{Provider: "local", Model: "global"}
	if err := config.Save(saved); err != nil {
		t.Fatal(err)
	}
	session, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := config.AssignCurrentModel(session, config.ProviderNameChatGPTSub, "gpt-5.5"); err != nil {
		t.Fatal(err)
	}
	provider := config.ProviderByName(session, config.ProviderNameChatGPTSub)
	if _, err := llm.NewCompletionBackend(context.Background(), session, provider); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(provider.BaseURL, "api.openai.com") {
		t.Fatalf("legacy address kept: %s", provider.BaseURL)
	}
	loaded, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Current != saved.Current {
		t.Fatalf("global model replaced by the session model: %+v", loaded.Current)
	}
}

type controlProvider struct {
	*httptest.Server
	mu       sync.Mutex
	requests []map[string]any
}

func newControlProvider(t *testing.T) *controlProvider {
	t.Helper()
	p := &controlProvider{}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			io.WriteString(w, `{"object":"list","data":[{"id":"test-model"},{"id":"second-model"}]}`)
			return
		}
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		p.mu.Lock()
		p.requests = append(p.requests, req)
		p.mu.Unlock()
		var prompt string
		results := 0
		for _, raw := range req["messages"].([]any) {
			message := raw.(map[string]any)
			if message["role"] == "user" {
				prompt, results = fmt.Sprint(message["content"]), 0
			} else if message["role"] == "tool" {
				results++
			}
		}
		delta, finish := map[string]any{"role": "assistant", "content": "ANSWER"}, "stop"
		source := map[string]string{
			"PLAN":   `a, b := sdk.CreatePlan("work", "Ship it", "Create the plan"); fmt.Println(a, b); c, d := sdk.AddTodo("work", "First step", "Add a todo"); fmt.Println(c, d)`,
			"WRITE":  `fmt.Println(sdk.WriteFile("blocked.txt", "content", "Write a file"))`,
			"NOPLAN": `a, b := sdk.DeletePlan("work", "Delete the plan"); fmt.Println(a, b)`,
		}[prompt]
		if source != "" && results == 0 {
			args, _ := json.Marshal(map[string]string{"intent": prompt, "source": "package main\nimport (\"fmt\"; \"sdk\")\nfunc main() { " + source + " }"})
			delta = map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "call-" + prompt, "type": "function", "function": map[string]any{"name": "orchestrate", "arguments": string(args)}}}}
			finish = "tool_calls"
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunks := []map[string]any{
			{"choices": []any{map[string]any{"index": 0, "delta": delta}}},
			{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": finish}}},
			{"choices": []any{}, "usage": map[string]any{"prompt_tokens": 100, "completion_tokens": 20, "total_tokens": 120, "cost": 0.25}},
		}
		for _, chunk := range chunks {
			chunk["id"], chunk["object"], chunk["model"] = "chunk", "chat.completion.chunk", "test-model"
			data, _ := json.Marshal(chunk)
			fmt.Fprintf(w, "data: %s\n\n", data)
		}
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *controlProvider) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.requests)
}

func TestACPBinarySessionControls(t *testing.T) {
	name := "solomon"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(t.TempDir(), name)
	build := exec.Command("go", "build", "-o", binary, "./cmd/solomon")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	provider := newControlProvider(t)
	home, cwd := t.TempDir(), t.TempDir()
	configPath := filepath.Join(home, "config.toml")
	for path, content := range map[string]string{
		filepath.Join(home, "mcp.json"): `{"mcpServers":{}}`,
		configPath:                      "[current]\nprovider = \"local\"\nmodel = \"test-model\"\n\n[providers.local]\nbase_url = \"" + provider.URL + "/v1\"\napi_key = \"test-key\"\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	launch := func() *acpClient {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		cmd := exec.CommandContext(ctx, binary, "acp")
		cmd.Env = append(os.Environ(), "SOLOMON_HOME="+home, "SOLOMON_MCP_CONFIG="+filepath.Join(home, "mcp.json"),
			"HTTPS_PROXY=http://127.0.0.1:1", "HTTP_PROXY=http://127.0.0.1:1", "NO_PROXY=127.0.0.1,localhost")
		return startACPProcess(t, cmd, cancel)
	}
	c := launch()
	c.init(t)
	session, _ := c.wait(t, c.request(t, "session/new", map[string]any{"cwd": cwd, "mcpServers": []any{}}))
	if session["error"] != nil {
		t.Fatal(session)
	}
	result := session["result"].(map[string]any)
	id := result["sessionId"].(string)
	advertised := c.next(t)["params"].(map[string]any)["update"].(map[string]any)
	names := map[string]bool{}
	for _, raw := range advertised["availableCommands"].([]any) {
		names[raw.(map[string]any)["name"].(string)] = true
	}
	for _, command := range []string{"help", "compact", "research", "btw", "rewind", "models", "worktrees", "access", "rules", "export"} {
		if !names[command] {
			t.Errorf("/%s is not advertised", command)
		}
	}
	for _, command := range []string{"connect", "new", "resume", "exit"} {
		if names[command] {
			t.Errorf("/%s is advertised", command)
		}
	}
	option := func(result map[string]any, key string) map[string]any {
		t.Helper()
		for _, raw := range result["configOptions"].([]any) {
			if item := raw.(map[string]any); item["id"] == key {
				return item
			}
		}
		t.Fatalf("option %s missing: %v", key, result)
		return nil
	}
	policy := agentpermissions.Active()
	for key, want := range map[string][2]string{"files": {policy.Files, policy.MaxFiles}, "web": {policy.Web, policy.MaxWeb}, "usage": {policy.Usage, policy.MaxUsage}} {
		got := option(result, key)
		levels := got["options"].([]any)
		if got["currentValue"] != want[0] || levels[len(levels)-1].(map[string]any)["value"] != want[1] {
			t.Fatalf("unexpected %s option: %v", key, got)
		}
	}
	prompt := func(text string) (string, []map[string]any) {
		t.Helper()
		request := c.request(t, "session/prompt", promptParams(id, text))
		var updates []map[string]any
		var output strings.Builder
		for {
			message := c.next(t)
			if message["method"] == "session/request_permission" {
				options := message["params"].(map[string]any)["options"].([]any)
				c.send(t, map[string]any{"jsonrpc": "2.0", "id": message["id"], "result": map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": options[0].(map[string]any)["optionId"]}}})
			}
			if message["id"] == float64(request) {
				if message["error"] != nil {
					t.Fatalf("%s failed: %v", text, message)
				}
				for _, update := range sessionUpdates(updates, "agent_message_chunk") {
					output.WriteString(update["content"].(map[string]any)["text"].(string))
				}
				return output.String(), updates
			}
			updates = append(updates, message)
		}
	}
	set := func(key, value string) map[string]any {
		t.Helper()
		response, _ := c.wait(t, c.request(t, "session/set_config_option", map[string]any{"sessionId": id, "configId": key, "value": value}))
		return response
	}

	text, updates := prompt("hello")
	metered := sessionUpdates(updates, "usage_update")
	if text != "ANSWER" || len(metered) != 1 || metered[0]["used"] != float64(120) || metered[0]["size"].(float64) <= 0 {
		t.Fatalf("usage not reported: %q %v", text, metered)
	}
	if cost := metered[0]["cost"].(map[string]any); cost["amount"] != 0.25 || cost["currency"] != "USD" {
		t.Fatalf("unexpected cost: %v", cost)
	}

	_, updates = prompt("PLAN")
	plans := sessionUpdates(updates, "plan")
	if len(plans) != 1 || !strings.Contains(fmt.Sprint(plans[0]), "First step") {
		t.Fatalf("plan not reported: %v", updates)
	}

	if set("usage", "invalid")["error"] == nil {
		t.Fatal("unknown usage level accepted")
	}
	if accepted := set("usage", "full")["error"] == nil; accepted != (policy.MaxUsage == "full") {
		t.Fatalf("full usage accepted: %v, maximum: %s", accepted, policy.MaxUsage)
	}
	if response := set("usage", "read-only"); response["error"] != nil || option(response["result"].(map[string]any), "usage")["currentValue"] != "read-only" {
		t.Fatalf("read-only usage rejected: %v", response)
	}
	prompt("WRITE")
	if _, err := os.Stat(filepath.Join(cwd, "blocked.txt")); err == nil {
		t.Fatal("read-only session wrote a file")
	}

	sent := provider.count()
	if text, _ = prompt("/help"); !strings.Contains(text, "/research") || provider.count() != sent {
		t.Fatalf("unexpected help: %q", text)
	}
	if text, _ = prompt("/version"); text == "" || strings.Contains(text, "SYSTEM") || strings.Contains(text, "\x1b") {
		t.Fatalf("unexpected command output: %q", text)
	}
	for command, want := range map[string]string{"/unknown": "unknown command", "/new": "managed by the client", "/fast off": "not supported", "/research list": "research"} {
		if text, _ = prompt(command); !strings.Contains(text, want) {
			t.Fatalf("%s returned %q", command, text)
		}
	}
	if text, _ = prompt("/btw what happened?"); text != "ANSWER" {
		t.Fatalf("side question returned %q", text)
	}
	if text, updates = prompt("/models local/second-model"); !strings.Contains(text, "second-model") || option(sessionUpdates(updates, "config_option_update")[1], "model")["currentValue"] != "local/second-model" {
		t.Fatalf("model not switched: %q %v", text, updates)
	}
	if _, updates = prompt("/chat"); len(sessionUpdates(updates, "current_mode_update")) != 1 {
		t.Fatalf("mode change not reported: %v", updates)
	}
	prompt("/agent")
	prompt("/language Italian")
	prompt("/reasoning high")
	if text, _ = prompt("/rewind 1"); !strings.Contains(text, "rewind") || strings.Contains(text, "cancelled") {
		t.Fatalf("rewind was not confirmed: %q", text)
	}
	if text, _ = prompt("/exec again"); text != "ANSWER" {
		t.Fatalf("/exec returned %q", text)
	}
	if text, _ = prompt("/compact"); text != "Conversation compacted." {
		t.Fatalf("/compact returned %q", text)
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	saved := string(data)
	if !strings.Contains(saved, "Italian") || !strings.Contains(saved, "model = 'test-model'") && !strings.Contains(saved, "model = \"test-model\"") {
		t.Fatalf("slash commands saved the wrong settings:\n%s", saved)
	}
	c.stop(t)

	c = launch()
	c.init(t)
	result = c.call(t, "session/resume", map[string]any{"sessionId": id, "cwd": cwd, "mcpServers": []any{}})
	if option(result, "usage")["currentValue"] != "read-only" || option(result, "model")["currentValue"] != "local/second-model" {
		t.Fatalf("session settings not restored: %v", result)
	}
	_, updates = prompt("hello again")
	metered = sessionUpdates(updates, "usage_update")
	if len(metered) != 1 || metered[0]["cost"].(map[string]any)["amount"].(float64) <= 0.25 {
		t.Fatalf("cumulative cost not restored: %v", metered)
	}
}
