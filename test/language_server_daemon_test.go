package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/gorilla/websocket"
)

type languageEditor struct {
	t        *testing.T
	socket   *websocket.Conn
	uri      string
	sequence int
}

func (e *languageEditor) send(method string, params map[string]any, request bool) {
	e.t.Helper()
	message := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	if request {
		e.sequence++
		message["id"] = e.sequence
	}
	if err := e.socket.WriteJSON(message); err != nil {
		e.t.Fatal(err)
	}
}

func (e *languageEditor) receive(accept func(map[string]any) bool) map[string]any {
	e.t.Helper()
	_ = e.socket.SetReadDeadline(time.Now().Add(15 * time.Second))
	for {
		var message map[string]any
		if err := e.socket.ReadJSON(&message); err != nil {
			e.t.Fatal(err)
		}
		if accept(message) {
			return message
		}
	}
}

func (e *languageEditor) request(method string, params map[string]any) any {
	e.t.Helper()
	e.send(method, params, true)
	reply := e.receive(func(message map[string]any) bool { return message["id"] == float64(e.sequence) })
	if reply["error"] != nil {
		e.t.Fatalf("%s: %v", method, reply["error"])
	}
	return reply["result"]
}

func (e *languageEditor) hover() string {
	e.t.Helper()
	result, _ := e.request("textDocument/hover", map[string]any{"textDocument": map[string]any{"uri": e.uri}, "position": map[string]any{"line": 0, "character": 0}}).(map[string]any)
	if result == nil {
		return ""
	}
	return result["contents"].(map[string]any)["value"].(string)
}

func (e *languageEditor) diagnostic(version int) string {
	e.t.Helper()
	message := e.receive(func(message map[string]any) bool {
		params, _ := message["params"].(map[string]any)
		return message["method"] == "textDocument/publishDiagnostics" && params["version"] == float64(version)
	})
	params := message["params"].(map[string]any)
	if params["uri"] != e.uri {
		e.t.Fatalf("diagnostics for %v", params["uri"])
	}
	return params["diagnostics"].([]any)[0].(map[string]any)["message"].(string)
}

func (e *languageEditor) change(version int, text string) {
	e.send("textDocument/didChange", map[string]any{"textDocument": map[string]any{"uri": e.uri, "version": version}, "contentChanges": []any{map[string]any{"text": text}}}, false)
}

func daemonLanguageProject(t *testing.T) (string, string) {
	t.Helper()
	root := writeProject(t, map[string]string{"one.fixture": "one\n", "pushes": ""})
	endpoint := projectFileOperationEndpoint(t, root)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	language := config.ProgrammingLanguage{Name: "Fixture", Mode: "custom", Command: []string{executable, "-test.run=^TestLanguageServerFixtureProcess$", "--", languageFixtureArgument}}
	if _, err := config.UpdateProgrammingLanguage("fixture", language, true); err != nil {
		t.Fatal(err)
	}
	remote := serverruntime.LanguageServersThroughDaemon(func(context.Context) error { return fmt.Errorf("the daemon was not reached") })
	local := agenttools.LanguageServers
	agenttools.LanguageServers = remote
	serverruntime.ForgetDaemonState()
	t.Cleanup(func() { agenttools.LanguageServers = local; serverruntime.ForgetDaemonState() })
	return root, strings.Split(endpoint, "/__solomon/")[0]
}

func openLanguageEditor(t *testing.T, root, base, name, text string) *languageEditor {
	t.Helper()
	query := url.Values{"project": {strings.Repeat("a", 64)}, "path": {name}, "language": {"fixture"}}
	socket, _, err := websocket.DefaultDialer.Dial(strings.Replace(base, "http:", "ws:", 1)+"/__solomon/language-server?"+query.Encode(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { socket.Close() })
	editor := &languageEditor{t: t, socket: socket, uri: programming.DocumentURI(filepath.Join(root, name))}
	result := editor.request("initialize", map[string]any{}).(map[string]any)["capabilities"].(map[string]any)
	if result["hoverProvider"] != true || result["textDocumentSync"].(map[string]any)["change"] != float64(1) {
		t.Fatalf("capabilities: %v", result)
	}
	editor.send("textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": editor.uri, "languageId": "fixture", "version": 1, "text": text}}, false)
	return editor
}

func TestLanguageServerIsSharedThroughTheDaemon(t *testing.T) {
	root, base := daemonLanguageProject(t)
	env := &agenttools.Env{ProjRoot: root}
	hover := func() languageResult {
		return mustQueryLanguage(t, env, map[string]any{"action": "hover", "path": "one.fixture", "line": 1})
	}
	if text := hover().Items[0].Detail; text != "one" {
		t.Fatalf("agent text: %q", text)
	}
	first := openLanguageEditor(t, root, base, "one.fixture", "one\n")
	process, text, _ := strings.Cut(first.diagnostic(1), " ")
	if text != "one\n" {
		t.Fatalf("editor diagnostics: %q", text)
	}
	first.change(2, "unsaved\n")
	if text := first.diagnostic(2); text != process+" unsaved\n" {
		t.Fatalf("diagnostics after an edit: %q", text)
	}
	if text := first.hover(); text != "unsaved\n" {
		t.Fatalf("editor hover: %q", text)
	}
	if result := hover(); result.Items[0].Detail != "unsaved" || !strings.Contains(result.Note, "unsaved changes") {
		t.Fatalf("the agent does not share the editor session: %+v", result)
	}
	if _, err := queryLanguage(env, map[string]any{"action": "rename", "path": "one.fixture", "line": 1, "newName": "plain", "apply": true}); err == nil || !strings.Contains(err.Error(), "unsaved changes") {
		t.Fatalf("a rename ignored unsaved changes: %v", err)
	}
	second := openLanguageEditor(t, root, base, "one.fixture", "one\n")
	if text := second.hover(); text != "" {
		t.Fatalf("an outdated editor got an answer for other text: %q", text)
	}
	second.change(2, "second\n")
	if text := second.diagnostic(2); text != process+" second\n" {
		t.Fatalf("the second editor started another server: %q", text)
	}
	second.socket.Close()
	deadline := time.Now().Add(10 * time.Second)
	for first.hover() != "unsaved\n" {
		if time.Now().After(deadline) {
			t.Fatal("the first editor did not get its text back")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := os.WriteFile(filepath.Join(root, "one.fixture"), []byte("unsaved\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	first.send("textDocument/didSave", map[string]any{"textDocument": map[string]any{"uri": first.uri}, "text": "unsaved\n"}, false)
	first.hover()
	if result := hover(); !strings.HasPrefix(result.Items[0].Detail, "unsaved\n") || strings.Contains(result.Note, "unsaved changes") {
		t.Fatalf("after saving: %+v", result)
	}
	if applied, err := queryLanguage(env, map[string]any{"action": "rename", "path": "one.fixture", "line": 1, "newName": "new", "apply": true}); err != nil || !applied.Applied {
		t.Fatalf("rename: %+v %v", applied, err)
	}
	if text := fixtureText(t, root, "one.fixture"); text != "newaved\n" {
		t.Fatalf("renamed text: %q", text)
	}
	first.socket.Close()
	for {
		if result := hover(); strings.HasPrefix(result.Items[0].Detail, "newaved\n") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a closed editor still hides the disk")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestLanguageServerDaemonAsksTheCallerForApproval(t *testing.T) {
	root, base := daemonLanguageProject(t)
	approvals := 0
	call := func(level string) error {
		ctx := usage.WithPolicy(context.Background(), usage.Policy{Level: level, Root: root, Files: "workspace", Approve: func(context.Context, usage.Request) error {
			approvals++
			return nil
		}})
		raw, _ := json.Marshal(map[string]any{"action": "hover", "path": "one.fixture", "line": 1, "intent": "check"})
		_, err := agenttools.Exec(ctx, &agenttools.Env{ProjRoot: root, AllowDeferredTools: true}, "agent", tooling.Invocation{Name: "languageServer", Args: raw})
		return err
	}
	if err := call("read-only"); err == nil || !strings.Contains(err.Error(), "read only") {
		t.Fatalf("read-only started a server: %v", err)
	}
	for range 2 {
		if err := call("ask-execution"); err != nil {
			t.Fatal(err)
		}
	}
	if approvals != 1 {
		t.Fatalf("approvals: %d", approvals)
	}
	editor := openLanguageEditor(t, root, base, "one.fixture", "one\n")
	editor.diagnostic(1)
	for _, level := range []string{"read-only", "ask"} {
		if err := call(level); err != nil {
			t.Fatalf("%s cannot query the editor session: %v", level, err)
		}
	}
	if approvals != 1 {
		t.Fatalf("a query on a running server asked for approval")
	}
	request, _ := http.NewRequest(http.MethodPost, base+"/__solomon/language-query", strings.NewReader(`{"action":"status"}`))
	request.Header.Set("Origin", base)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("a web page queried the language server: %s", response.Status)
	}
}

func TestLanguageServerLeavesARemovedProject(t *testing.T) {
	root, base := daemonLanguageProject(t)
	env := &agenttools.Env{ProjRoot: root}
	mustQueryLanguage(t, env, map[string]any{"action": "hover", "path": "one.fixture", "line": 1})
	if status := mustQueryLanguage(t, env, map[string]any{"action": "status"}); len(status.Items) != 1 || status.Items[0].Kind != "running" {
		t.Fatalf("status: %+v", status)
	}
	request, _ := http.NewRequest(http.MethodDelete, base+"/__solomon/projects/"+strings.Repeat("a", 64)+"/disk", nil)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if _, err := os.Stat(root); response.StatusCode != http.StatusOK || !os.IsNotExist(err) {
		t.Fatalf("removal: %s, project: %v", response.Status, err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "one.fixture"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if status := mustQueryLanguage(t, env, map[string]any{"action": "status"}); len(status.Items) != 1 || status.Items[0].Kind != "available" {
		t.Fatalf("the server outlived its project: %+v", status)
	}
}
