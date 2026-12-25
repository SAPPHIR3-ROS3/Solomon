package test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

func nodeCommand(t *testing.T, script string) string {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	return `node -e "` + script + `"`
}

func nodeServer(t *testing.T, port int, host string) string {
	return nodeCommand(t, fmt.Sprintf(`require('http').createServer((q,r)=>{if(q.url=='/write')require('fs').writeFileSync('by-server.txt','x');r.end('hello from '+process.pid)}).listen(%d,'%s',()=>console.log('listening'))`, port, host))
}

func shellCall(ctx context.Context, t *testing.T, r *agentruntime.Runtime, args map[string]any) (map[string]any, error) {
	t.Helper()
	args["intent"] = "test shell"
	raw, _ := json.Marshal(args)
	env := r.ToolEnvForTest()
	env.Agent = filelocks.Agent{ID: "main-agent", Name: "main"}
	env.ParentToolName, env.AllowDeferredTools = "orchestrate", true
	result, err := agenttools.Exec(ctx, env, "agent", tooling.Invocation{Name: "shell", Args: raw})
	if err != nil {
		return nil, err
	}
	data, _ := json.Marshal(result)
	var values map[string]any
	return values, json.Unmarshal(data, &values)
}

func fetchLocal(port int, path string) string {
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	response, err := client.Get(fmt.Sprintf("http://localhost:%d%s", port, path))
	if err != nil {
		return "FAIL " + err.Error()
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	return string(data)
}

func waitClosed(t *testing.T, port int) {
	t.Helper()
	for range 50 {
		if strings.HasPrefix(fetchLocal(port, "/"), "FAIL") {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("port %d is still open", port)
}

type shellPlace struct {
	name    string
	host    bool
	managed bool
	policy  usage.Policy
}

func shellPlaces(root string) []shellPlace {
	sandbox := usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"}
	return []shellPlace{
		{name: "sandbox", policy: sandbox},
		{name: "sandbox with Web policy", policy: sandbox, managed: true},
		{name: "host", host: true, policy: usage.Policy{Level: "ask-execution", Root: root, Files: "workspace"}},
	}
}

func (p shellPlace) context(ctx context.Context) context.Context {
	policy := p.policy
	policy.Approve = func(context.Context, usage.Request) error { return nil }
	ctx = usage.WithPolicy(ctx, policy)
	if p.managed {
		ctx = webaccess.WithPolicy(ctx, "ask", func(_ context.Context, req webaccess.Request, _ string) error {
			return fmt.Errorf("unexpected Web approval for %s", req.URL)
		})
	}
	return ctx
}

func requireSandbox(t *testing.T, place shellPlace) {
	t.Helper()
	if runtime.GOOS == "linux" && !place.host {
		if _, err := exec.LookPath("bwrap"); err != nil {
			t.Skip("bubblewrap is not installed")
		}
	}
}

func TestBackgroundShellServesItsPort(t *testing.T) {
	for _, place := range shellPlaces("") {
		for _, address := range []string{"127.0.0.1", "localhost"} {
			t.Run(place.name+" "+address, func(t *testing.T) {
				requireSandbox(t, place)
				rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
				place.policy.Root = rt.ProjRoot
				ctx := place.context(t.Context())
				port := freePort(t)
				started, err := shellCall(ctx, t, rt, map[string]any{"command": nodeServer(t, port, address), "run_in_background": true, "ports": []int{port}, "trueshell": place.host})
				if err != nil {
					t.Fatal(err)
				}
				if started["notice"] != nil || started["status"] != "running" {
					t.Fatalf("started=%v", started)
				}
				if got := fetchLocal(port, "/"); !strings.HasPrefix(got, "hello from") {
					t.Fatalf("from the browser: %q", got)
				}
				client := nodeCommand(t, fmt.Sprintf(`fetch('http://localhost:%d/').then(r=>r.text()).then(t=>console.log('client got',t))`, port))
				if result, err := shellCall(ctx, t, rt, map[string]any{"command": client, "trueshell": place.host}); err != nil || !strings.Contains(fmt.Sprint(result["output"]), "client got hello") {
					t.Fatalf("from another command: %v err=%v", result, err)
				}
				if place.managed {
					curl := fmt.Sprintf("curl -s http://localhost:%d/", port)
					if result, err := shellCall(ctx, t, rt, map[string]any{"command": curl}); err != nil || !strings.Contains(fmt.Sprint(result["output"]), "hello from") {
						t.Fatalf("through the Web proxy: %v err=%v", result, err)
					}
				}
				if _, err := shellCall(ctx, t, rt, map[string]any{"command": nodeServer(t, port, address), "run_in_background": true, "ports": []int{port}, "trueshell": place.host}); err == nil || !strings.Contains(err.Error(), fmt.Sprint(port)) {
					t.Fatalf("busy port: %v", err)
				}
				id := started["runId"].(string)
				if stopped, err := callRuntimeTool(t, rt, "activeRuns", map[string]any{"action": "stop", "runId": id}); err != nil || stopped["run"].(map[string]any)["status"] != "stopped" {
					t.Fatalf("stop=%v err=%v", stopped, err)
				}
				waitClosed(t, port)
				if logs, err := callRuntimeTool(t, rt, "runLogs", map[string]any{"runId": id}); err != nil || !strings.Contains(fmt.Sprint(logs["output"]), "listening") {
					t.Fatalf("logs=%v err=%v", logs, err)
				}
			})
		}
	}
}

func TestBackgroundShellReportsFailures(t *testing.T) {
	rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
	if _, err := shellCall(t.Context(), t, rt, map[string]any{"command": "echo broken; exit 3", "run_in_background": true}); err == nil || !strings.Contains(err.Error(), "exit code 3") || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("early failure: %v", err)
	}
	if _, err := shellCall(t.Context(), t, rt, map[string]any{"command": "echo x", "ports": []int{4000}}); err == nil || !strings.Contains(err.Error(), "StartShell") {
		t.Fatalf("ports without background: %v", err)
	}
	for _, ports := range [][]int{{0}, {70000}, {4000, 4000}} {
		if _, err := shellCall(t.Context(), t, rt, map[string]any{"command": "echo x", "run_in_background": true, "ports": ports}); err == nil {
			t.Fatalf("ports %v were accepted", ports)
		}
	}
}

func TestBackgroundShellOutlivesTheTurn(t *testing.T) {
	port := freePort(t)
	start := fmt.Sprintf("id, err := sdk.StartShell(%q, []int{%d}, \"start the server\")\nif err != nil { panic(err) }\nfmt.Println(\"run\", id)", nodeServer(t, port, "localhost"), port)
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: []llm.AssistantTurnResult{
		{ToolCalls: []llm.AssistantToolCall{scriptCall("serve", start, nil)}},
		{Content: "server started"},
		{Content: "server used"},
		{Content: "server gone"},
	}}
	rt := newTurnLoopRuntime(t, backend, nil, func(r *agentruntime.Runtime) {
		r.ApproveUsage = func(context.Context, usage.Request) error { return nil }
	})
	if err := rt.RunPromptOnce(t.Context(), "start it"); err != nil {
		t.Fatal(err)
	}
	if got := fetchLocal(port, "/"); !strings.HasPrefix(got, "hello from") {
		t.Fatalf("the server stopped with the turn: %q", got)
	}
	if got := fetchLocal(port, "/write"); !strings.HasPrefix(got, "hello") {
		t.Fatal(got)
	}
	if err := os.Remove(filepath.Join(rt.ProjRoot, "by-server.txt")); err != nil {
		t.Fatal(err)
	}
	backend.onTurn = func() { fetchLocal(port, "/write") }
	if err := rt.RunPromptOnce(t.Context(), "use it"); err != nil {
		t.Fatal(err)
	}
	backend.onTurn = nil
	last := rt.Session.Messages[len(rt.Session.Messages)-1]
	if len(last.FileChanges) != 1 || last.FileChanges[0].Path != "by-server.txt" || !strings.Contains(last.FileChanges[0].Process, "createServer") {
		t.Fatalf("changes of the server=%+v", last.FileChanges)
	}
	if err := runs.Default.StopChat(t.Context(), rt.ProjHex, rt.Session.ID); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, port)
	if err := rt.RunPromptOnce(t.Context(), "still there?"); err != nil {
		t.Fatal(err)
	}
	told := 0
	for _, message := range rt.Session.Messages {
		if strings.HasPrefix(message.Content, "[run-ended]") && strings.Contains(message.Content, "stopped with the chat") {
			told++
		}
	}
	if told != 1 {
		t.Fatalf("the agent was told %d times: %+v", told, rt.Session.Messages)
	}
}
