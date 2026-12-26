package test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

func saveSurfaceTestConfig(t *testing.T, urls map[string]string) {
	t.Helper()
	root := config.EmptyRoot()
	root.Providers = map[string]*config.Provider{}
	for name, url := range urls {
		root.Providers[name] = &config.Provider{Name: name, BaseURL: url, APIKey: "test-key"}
	}
	root.Current = config.Current{Provider: "one", Model: "alpha"}
	root.ReasoningEffort = "high"
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
}

func loadSurfaceForTest(t *testing.T, name string) *config.Root {
	t.Helper()
	root, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := config.UseSurface(root, name); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestSurfacesKeepTheirOwnSelection(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	saveSurfaceTestConfig(t, map[string]string{"one": "http://127.0.0.1:1/v1", "two": "http://127.0.0.1:2/v1"})
	want := config.Current{Provider: "one", Model: "alpha"}
	for _, name := range []string{config.SurfaceACP, config.SurfaceExec} {
		if got := loadSurfaceForTest(t, name); got.Current != want || got.ReasoningEffort != "high" {
			t.Fatalf("%s started with %+v %q", name, got.Current, got.ReasoningEffort)
		}
	}
	if _, err := config.UpdateReasoningEffort("low"); err != nil {
		t.Fatal(err)
	}
	if _, err := config.UpdateCurrentModel("two", "beta"); err != nil {
		t.Fatal(err)
	}
	if err := config.UpdateSurfaceMode(config.SurfaceACP, "one", "alpha", config.ModelMode{}, func(mode *config.ModelMode) { mode.ReasoningEffort = "medium" }); err != nil {
		t.Fatal(err)
	}
	for name, effort := range map[string]string{config.SurfaceACP: "medium", config.SurfaceExec: "high"} {
		root := loadSurfaceForTest(t, name)
		if root.Current != want || root.ReasoningEffort != effort {
			t.Fatalf("%s = %+v %q, want %+v %q", name, root.Current, root.ReasoningEffort, want, effort)
		}
		root.UserName = "changed by " + name
		if err := config.Save(root); err != nil {
			t.Fatal(err)
		}
		saved, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		if saved.Current != (config.Current{Provider: "two", Model: "beta"}) || saved.UserName != root.UserName {
			t.Fatalf("%s changed the default to %+v (%q)", name, saved.Current, saved.UserName)
		}
	}
}

func TestSurfaceWithRemovedProvider(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	saveSurfaceTestConfig(t, map[string]string{"one": "http://127.0.0.1:1/v1", "two": "http://127.0.0.1:2/v1"})
	loadSurfaceForTest(t, config.SurfaceACP)
	loadSurfaceForTest(t, config.SurfaceExec)
	if _, err := config.RemoveProvider("one"); err != nil {
		t.Fatal(err)
	}
	if _, err := config.UpdateCurrentModel("two", "beta"); err != nil {
		t.Fatal(err)
	}
	if got := loadSurfaceForTest(t, config.SurfaceACP).Current.Provider; got != "two" {
		t.Fatalf("ACP provider = %q", got)
	}
	root, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := config.UseSurface(root, config.SurfaceExec); !errors.Is(err, config.ErrSurfaceProvider) {
		t.Fatalf("exec error = %v", err)
	}
}

func TestStaleSettingsSaveKeepsTheNewDefaultModel(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	saveSurfaceTestConfig(t, map[string]string{"one": "http://127.0.0.1:1/v1", "two": "http://127.0.0.1:2/v1"})
	stale, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := config.UpdateCurrentModel("two", "beta"); err != nil {
		t.Fatal(err)
	}
	stale.UserName = "renamed"
	if err := config.Save(stale); err != nil {
		t.Fatal(err)
	}
	saved, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if saved.Current.Provider != "two" || saved.UserName != "renamed" || stale.Current.Provider != "one" {
		t.Fatalf("saved = %+v %q, session = %+v", saved.Current, saved.UserName, stale.Current)
	}
	if err := config.AssignCurrentModel(stale, "one", "alpha"); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(stale); err != nil {
		t.Fatal(err)
	}
	if saved, err = config.Load(); err != nil || saved.Current.Provider != "one" {
		t.Fatalf("explicit choice was not saved: %+v %v", saved.Current, err)
	}
}

func surfaceTestProvider(t *testing.T) (string, chan string) {
	t.Helper()
	models := make(chan string, 32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			_, _ = io.WriteString(w, `{"object":"list","data":[{"id":"alpha","object":"model"},{"id":"beta","object":"model"}]}`)
			return
		}
		var request struct{ Model string }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		models <- request.Model
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"id\":\"x\",\"object\":\"chat.completion.chunk\",\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(server.Close)
	return server.URL + "/v1", models
}

func TestExecIgnoresTheDefaultModel(t *testing.T) {
	cliHome(t)
	oneURL, one := surfaceTestProvider(t)
	twoURL, two := surfaceTestProvider(t)
	saveSurfaceTestConfig(t, map[string]string{"one": oneURL, "two": twoURL})
	directory := t.TempDir()
	run := func(wantCode int, arguments ...string) string {
		t.Helper()
		stdout, stderr, code := runSolomon(t, directory, "", nil, append([]string{"exec", "--json"}, arguments...)...)
		if code != wantCode {
			t.Fatalf("exec %v: exit %d\n%s\n%s", arguments, code, stdout, stderr)
		}
		return stdout + stderr
	}
	run(0, "first")
	expectChatModelRequest(t, one, "alpha")
	if _, err := config.UpdateCurrentModel("two", "beta"); err != nil {
		t.Fatal(err)
	}
	drainChatModelRequests(one, two)
	run(0, "second")
	expectChatModelRequest(t, one, "alpha")
	if len(two) != 0 {
		t.Fatal("exec followed the default model")
	}
	run(0, "--model", "two/other", "third")
	expectChatModelRequest(t, two, "other")
	if output := run(3, "--model", "missing/other", "fourth"); !strings.Contains(output, "missing") {
		t.Fatalf("unknown provider output: %s", output)
	}
	drainChatModelRequests(one, two)
	run(0, "fifth")
	expectChatModelRequest(t, one, "alpha")
	saved, err := config.Load()
	if err != nil || saved.Current != (config.Current{Provider: "two", Model: "beta"}) {
		t.Fatalf("exec changed the default to %+v, %v", saved.Current, err)
	}
}

func TestACPAndDefaultsDoNotAffectEachOther(t *testing.T) {
	binary := acpBinary(t)
	home, cwd := cliHome(t), t.TempDir()
	oneURL, _ := surfaceTestProvider(t)
	twoURL, _ := surfaceTestProvider(t)
	saveSurfaceTestConfig(t, map[string]string{"one": oneURL, "two": twoURL})
	if err := os.WriteFile(filepath.Join(home, "mcp.json"), []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	command := exec.CommandContext(ctx, binary, "acp")
	command.Env = append(os.Environ(), "SOLOMON_HOME="+home, "SOLOMON_MCP_CONFIG="+filepath.Join(home, "mcp.json"))
	client := startACPProcess(t, command, cancel)
	client.init(t)
	open := func() (string, map[string]string) {
		session := client.call(t, "session/new", map[string]any{"cwd": cwd, "mcpServers": []any{}})
		values := map[string]string{}
		for _, raw := range session["configOptions"].([]any) {
			option := raw.(map[string]any)
			values[option["id"].(string)], _ = option["currentValue"].(string)
		}
		return session["sessionId"].(string), values
	}
	id, _ := open()
	client.call(t, "session/set_config_option", map[string]any{"sessionId": id, "configId": "reasoning", "value": "low"})
	client.call(t, "session/set_config_option", map[string]any{"sessionId": id, "configId": "model", "value": "two/beta"})
	saved, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if saved.Current != (config.Current{Provider: "one", Model: "alpha"}) || saved.ReasoningEffort != "high" {
		t.Fatalf("ACP changed the defaults to %+v %q", saved.Current, saved.ReasoningEffort)
	}
	if _, err := config.UpdateCurrentModel("two", "beta"); err != nil {
		t.Fatal(err)
	}
	if _, values := open(); values["model"] != "one/alpha" || values["reasoning"] != "low" {
		t.Fatalf("a new ACP session followed the defaults: %v", values)
	}
	client.stop(t)
}
