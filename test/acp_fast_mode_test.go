package test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/acp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

type fastRunner struct {
	savedRunner
	fast bool
}

func (r *fastRunner) Configuration() map[string]any {
	return map[string]any{"configOptions": []any{
		map[string]any{"id": "model", "type": "select", "currentValue": "one", "options": []any{}},
		map[string]any{"id": "fast", "category": "speed", "type": "boolean", "currentValue": r.fast},
	}}
}

func (r *fastRunner) Configure(_ context.Context, key, value string) error {
	if key == "fast" {
		if value != "on" && value != "off" {
			return fmt.Errorf("unexpected value %q", value)
		}
		r.fast = value == "on"
	}
	return nil
}

func (r *fastRunner) PromptContent(_ context.Context, _ []acp.Content, emit func(acp.Update)) error {
	emit(acp.Update{"sessionUpdate": "config_option_update", "configOptions": r.Configuration()["configOptions"]})
	return nil
}

func fastFactory(context.Context, string, []json.RawMessage) (acp.Runner, error) {
	return &fastRunner{fast: true}, nil
}

func fastOption(t *testing.T, result map[string]any) map[string]any {
	t.Helper()
	options, _ := result["configOptions"].([]any)
	for _, raw := range options {
		if option := raw.(map[string]any); option["id"] == "fast" {
			return option
		}
	}
	t.Fatalf("fast mode option missing: %v", result)
	return nil
}

func booleanClient(t *testing.T, c *acpClient) {
	t.Helper()
	c.call(t, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{
		"session": map[string]any{"configOptions": map[string]any{"boolean": map[string]any{}}},
	}})
}

func TestACPFastModeFollowsClientCapability(t *testing.T) {
	storage, cwd := t.TempDir(), t.TempDir()
	c := startACP(t, storage, fastFactory)
	booleanClient(t, c)
	session := c.call(t, "session/new", map[string]any{"cwd": cwd, "mcpServers": []any{}})
	id := session["sessionId"].(string)
	if option := fastOption(t, session); option["type"] != "boolean" || option["currentValue"] != true {
		t.Fatalf("unexpected boolean option: %v", option)
	}
	set := func(c *acpClient, key string, value any) map[string]any {
		t.Helper()
		response, updates := c.wait(t, c.request(t, "session/set_config_option", map[string]any{"sessionId": id, "configId": key, "value": value}))
		if response["error"] != nil {
			return response
		}
		result := response["result"].(map[string]any)
		update := updates[len(updates)-1]["params"].(map[string]any)["update"].(map[string]any)
		if fmt.Sprint(fastOption(t, update)) != fmt.Sprint(fastOption(t, result)) {
			t.Fatalf("notification differs from response: %v %v", update, result)
		}
		return result
	}
	if option := fastOption(t, set(c, "fast", false)); option["currentValue"] != false {
		t.Fatalf("boolean value ignored: %v", option)
	}
	if set(c, "model", true)["error"] == nil {
		t.Fatal("select option accepted a boolean")
	}
	invalid, _ := c.wait(t, c.request(t, "session/set_config_option", map[string]any{"sessionId": id, "configId": "fast", "value": 1}))
	if invalid["error"] == nil {
		t.Fatal("numeric value accepted")
	}
	c.call(t, "session/prompt", promptParams(id, "hello"))
	c.stop(t)

	c = startACP(t, storage, fastFactory)
	c.init(t)
	response, updates := c.wait(t, c.request(t, "session/load", map[string]any{"sessionId": id, "cwd": cwd, "mcpServers": []any{}}))
	if response["error"] != nil {
		t.Fatal(response)
	}
	replayed := false
	for _, message := range updates {
		update := message["params"].(map[string]any)["update"].(map[string]any)
		if update["sessionUpdate"] == "config_option_update" {
			replayed = true
			if fastOption(t, update)["type"] != "select" {
				t.Fatalf("replayed a boolean option to an unsupported client: %v", update)
			}
		}
	}
	if !replayed {
		t.Fatal("configuration history was not replayed")
	}
	option := fastOption(t, response["result"].(map[string]any))
	choices := option["options"].([]any)
	if option["type"] != "select" || option["currentValue"] != "on" || len(choices) != 2 || choices[0].(map[string]any)["value"] != "off" {
		t.Fatalf("unexpected select fallback: %v", option)
	}
	if option := fastOption(t, set(c, "fast", "off")); option["currentValue"] != "off" {
		t.Fatalf("select value ignored: %v", option)
	}
}

func TestModelFastModeUpdatePreservesOtherPreferences(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	root := config.EmptyRoot()
	root.Providers = map[string]*config.Provider{"test": {Name: "test"}}
	root.Current = config.Current{Provider: "test", Model: "alpha"}
	root.ReasoningEffort = "low"
	root.ModelModes = map[string]map[string]config.ModelMode{"test": {"beta": {ReasoningEffort: "high"}}}
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	for _, model := range []string{"beta", "gamma"} {
		if _, err := config.UpdateModelFastMode("test", model, false); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if saved.Current.Model != "alpha" || !saved.EffectiveFastMode() {
		t.Fatal("updating another model changed the active model")
	}
	for model, effort := range map[string]string{"beta": "high", "gamma": "low"} {
		mode := saved.ModelModes["test"][model]
		if mode.ReasoningEffort != effort || mode.FastMode == nil || *mode.FastMode {
			t.Fatalf("unexpected %s preferences: %+v", model, mode)
		}
	}
	if saved, err = config.UpdateModelFastMode("test", "alpha", false); err != nil {
		t.Fatal(err)
	}
	if saved.EffectiveFastMode() || saved.ReasoningEffort != "low" {
		t.Fatal("active model preferences are wrong")
	}
	if _, err = config.UpdateModelFastMode("missing", "alpha", true); err == nil {
		t.Fatal("unknown provider accepted")
	}
}

func TestACPBinaryFastModePersists(t *testing.T) {
	binary := acpBinary(t)
	home, cwd := cliHome(t), t.TempDir()
	files := map[string]string{
		"mcp.json": `{"mcpServers":{}}`,
		"config.toml": "[current]\nprovider = \"Cursor Sub\"\nmodel = \"test-model\"\n\n[providers.\"Cursor Sub\"]\nbase_url = \"https://api2.cursor.sh\"\n" +
			"auth_kind = \"oauth_cursor\"\noauth_access_token = \"fixture\"\noauth_expires_at = \"2099-01-01T00:00:00Z\"\n",
	}
	for file, content := range files {
		if err := os.WriteFile(filepath.Join(home, file), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	launch := func() *acpClient {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		cmd := exec.CommandContext(ctx, binary, "acp")
		cmd.Env = append(os.Environ(), "SOLOMON_HOME="+home, "SOLOMON_MCP_CONFIG="+filepath.Join(home, "mcp.json"),
			"HTTPS_PROXY=http://127.0.0.1:1", "HTTP_PROXY=http://127.0.0.1:1", "NO_PROXY=127.0.0.1,localhost")
		return startACPProcess(t, cmd, cancel)
	}
	c := launch()
	booleanClient(t, c)
	session := c.call(t, "session/new", map[string]any{"cwd": cwd, "mcpServers": []any{}})
	id := session["sessionId"].(string)
	if option := fastOption(t, session); option["category"] != "speed" || option["currentValue"] != true {
		t.Fatalf("unexpected initial fast mode: %v", option)
	}
	result := c.call(t, "session/set_config_option", map[string]any{"sessionId": id, "configId": "fast", "type": "boolean", "value": false})
	if fastOption(t, result)["currentValue"] != false {
		t.Fatalf("fast mode not disabled: %v", result)
	}
	c.stop(t)
	c = launch()
	c.init(t)
	result = c.call(t, "session/resume", map[string]any{"sessionId": id, "cwd": cwd, "mcpServers": []any{}})
	if fastOption(t, result)["currentValue"] != "off" {
		t.Fatalf("fast mode not restored: %v", result)
	}
	rejected, _ := c.wait(t, c.request(t, "session/set_config_option", map[string]any{"sessionId": id, "configId": "fast", "value": "maybe"}))
	if rejected["error"] == nil {
		t.Fatal("invalid fast mode accepted")
	}
	c.stop(t)
	setSolomonHome(t, home)
	saved, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !saved.EffectiveFastMode() {
		t.Fatal("ACP changed the default fast mode")
	}
	surface, err := config.ReadSurface(config.SurfaceACP)
	if err != nil || surface == nil {
		t.Fatalf("ACP selection was not saved: %v", err)
	}
	if fast := surface.ModelModes["Cursor Sub"]["test-model"].FastMode; fast == nil || *fast {
		t.Fatal("fast mode preference was not saved")
	}
}
