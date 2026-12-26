package test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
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
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/test/wfptest"
)

// freePort avoids the ports that systems hand out by themselves: a test process
// that runs at the same time could get the same one before it is used.
func freePort(t *testing.T) int {
	t.Helper()
	for range 100 {
		port := 10000 + rand.IntN(22000)
		if portIsFree("127.0.0.1", port) && portIsFree("::1", port) {
			return port
		}
	}
	t.Fatal("no free port")
	return 0
}

func portIsFree(host string, port int) bool {
	listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err == nil {
		_ = listener.Close()
	}
	// Without IPv6 the address itself is missing.
	return err == nil || host == "::1" && !ipv6Loopback()
}

func ipv6Loopback() bool {
	listener, err := net.Listen("tcp", "[::1]:0")
	if err == nil {
		_ = listener.Close()
	}
	return err == nil
}

func serverCommand(t *testing.T, node, python string) string {
	t.Helper()
	if _, err := exec.LookPath("node"); err == nil {
		return `node -e "` + node + `"`
	}
	if _, err := exec.LookPath("python3"); err != nil || runtime.GOOS == "windows" {
		t.Skip("neither node nor python3 is installed")
	}
	return `python3 -u -c "` + python + `"`
}

func httpServer(t *testing.T, port int, host string) string {
	return serverCommand(t,
		fmt.Sprintf(`require('http').createServer((q,r)=>{if(q.url=='/write')require('fs').writeFileSync('by-server.txt','x');r.end('hello from '+process.pid)}).listen(%d,'%s',()=>console.log('listening'))`, port, host),
		fmt.Sprintf(`import os,socket,http.server as h
class createServer(h.BaseHTTPRequestHandler):
 def do_GET(q):
  if q.path=='/write': open('by-server.txt','w').write('x')
  q.send_response(200); q.end_headers(); q.wfile.write(b'hello from %%d'%%os.getpid())
host='%s'
h.HTTPServer.address_family=socket.AF_INET6 if ':' in host else socket.AF_INET
s=h.ThreadingHTTPServer((host,%d),createServer); print('listening'); s.serve_forever()`, host, port))
}

func httpClient(t *testing.T, port int) string {
	return serverCommand(t,
		fmt.Sprintf(`fetch('http://localhost:%d/').then(r=>r.text()).then(t=>console.log('client got',t))`, port),
		fmt.Sprintf(`import urllib.request as u; print('client got',u.build_opener(u.ProxyHandler({})).open('http://localhost:%d/').read().decode())`, port))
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
	host := usage.Policy{Level: "ask-execution", Root: root, Files: "workspace"}
	places := []shellPlace{
		{name: "sandbox", policy: sandbox},
		{name: "sandbox with Web policy", policy: sandbox, managed: true},
		{name: "host", host: true, policy: host},
	}
	if runtime.GOOS == "linux" || wfptest.Available() {
		places = append(places, shellPlace{name: "host with Web policy", host: true, policy: host, managed: true})
	}
	return places
}

func (p shellPlace) addresses() []string {
	addresses := []string{"127.0.0.1", "localhost"}
	if !p.host {
		addresses = append(addresses, "0.0.0.0")
		if ipv6Loopback() {
			addresses = append(addresses, "::1", "::")
		}
	}
	return addresses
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
		for _, address := range place.addresses() {
			t.Run(place.name+" "+address, func(t *testing.T) {
				requireSandbox(t, place)
				rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
				place.policy.Root = rt.ProjRoot
				ctx := place.context(t.Context())
				port := freePort(t)
				started, err := shellCall(ctx, t, rt, map[string]any{"command": httpServer(t, port, address), "run_in_background": true, "ports": []int{port}, "trueshell": place.host})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = runs.Default.StopChat(context.Background(), rt.ProjHex, rt.Session.ID) })
				if started["notice"] != nil || started["status"] != "running" {
					t.Fatalf("started=%v", started)
				}
				if got := fetchLocal(port, "/"); !strings.HasPrefix(got, "hello from") {
					t.Fatalf("from the browser: %q", got)
				}
				if !place.host {
					requireOffTheNetwork(t, port)
				}
				client := httpClient(t, port)
				if result, err := shellCall(ctx, t, rt, map[string]any{"command": client, "trueshell": place.host}); err != nil || !strings.Contains(fmt.Sprint(result["output"]), "client got hello") {
					t.Fatalf("from another command: %v err=%v", result, err)
				}
				if place.managed {
					curl := fmt.Sprintf("curl -s http://localhost:%d/", port)
					if runtime.GOOS == "windows" {
						curl = strings.Replace(curl, "curl", "curl.exe", 1)
					}
					if result, err := shellCall(ctx, t, rt, map[string]any{"command": curl, "trueshell": place.host}); err != nil || !strings.Contains(fmt.Sprint(result["output"]), "hello from") {
						t.Fatalf("through the Web proxy: %v err=%v", result, err)
					}
				}
				if _, err := shellCall(ctx, t, rt, map[string]any{"command": httpServer(t, port, address), "run_in_background": true, "ports": []int{port}, "trueshell": place.host}); err == nil || !strings.Contains(err.Error(), fmt.Sprint(port)) {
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
	started, err := shellCall(t.Context(), t, rt, map[string]any{"command": "echo broken; exit 3", "run_in_background": true})
	failure := fmt.Sprint(err)
	if err == nil {
		id := started["runId"]
		if _, err := callRuntimeTool(t, rt, "activeRuns", map[string]any{"action": "wait", "runId": id}); err != nil {
			t.Fatal(err)
		}
		logs, err := callRuntimeTool(t, rt, "runLogs", map[string]any{"runId": id})
		if err != nil || logs["status"] != "failed" {
			t.Fatalf("failure after the start: %v err=%v", logs, err)
		}
		failure = fmt.Sprint(logs["reason"], logs["output"])
	}
	if !strings.Contains(failure, "exit code 3") || !strings.Contains(failure, "broken") {
		t.Fatalf("failure of the command: %s", failure)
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
	start := fmt.Sprintf("id, err := sdk.StartShell(%q, []int{%d}, \"start the server\")\nif err != nil { panic(err) }\nfmt.Println(\"run\", id)", httpServer(t, port, "localhost"), port)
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

func TestBackgroundShellStopEndsEveryProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses Unix sessions")
	}
	for i, place := range shellPlaces("") {
		t.Run(place.name, func(t *testing.T) {
			requireSandbox(t, place)
			rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
			place.policy.Root = rt.ProjRoot
			ctx := place.context(t.Context())
			port := freePort(t)
			pause := fmt.Sprintf("sleep %d%d", 100+i, port)
			detached := serverCommand(t,
				fmt.Sprintf(`require('child_process').spawn('sh',['-c','%s1; :'],{detached:true,stdio:'ignore'})`, pause),
				fmt.Sprintf(`import subprocess as s; s.Popen(['sh','-c','%s1; :'],start_new_session=True,stdin=s.DEVNULL,stdout=s.DEVNULL,stderr=s.DEVNULL).wait()`, pause))
			command := fmt.Sprintf("%s2 & (%s3 &) ; %s & %s & wait", pause, pause, detached, httpServer(t, port, "localhost"))
			started, err := shellCall(ctx, t, rt, map[string]any{"command": command, "run_in_background": true, "ports": []int{port}, "trueshell": place.host})
			if err != nil {
				t.Fatal(err)
			}
			alive := func() string {
				found, _ := exec.Command("pgrep", "-fl", "^"+pause).CombinedOutput()
				return string(found)
			}
			waitProcesses := func(count int) {
				t.Helper()
				found := ""
				for range 50 {
					if found = alive(); strings.Count(found, "sleep") == count {
						return
					}
					time.Sleep(100 * time.Millisecond)
				}
				t.Fatalf("want %d processes, found %q", count, found)
			}
			waitProcesses(3)
			if _, err := callRuntimeTool(t, rt, "activeRuns", map[string]any{"action": "stop", "runId": started["runId"]}); err != nil {
				t.Fatal(err)
			}
			waitProcesses(0)
			waitClosed(t, port)
			if listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err != nil {
				t.Fatalf("the port is not free: %v", err)
			} else {
				listener.Close()
			}
		})
	}
}
