package test

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
)

func nodeCommand(t *testing.T, script string) string {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	return `node -e "` + script + `"`
}

func requireOffTheNetwork(t *testing.T, port int) {
	t.Helper()
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	var probes sync.WaitGroup
	for _, address := range addresses {
		network, ok := address.(*net.IPNet)
		if !ok || network.IP.IsLoopback() || network.IP.IsLinkLocalUnicast() {
			continue
		}
		probes.Go(func() {
			target := net.JoinHostPort(network.IP.String(), fmt.Sprint(port))
			if conn, err := net.DialTimeout("tcp", target, time.Second); err == nil {
				_ = conn.Close()
				t.Errorf("the port of the sandbox is open on %s", target)
			}
		})
	}
	probes.Wait()
}

func startServer(t *testing.T, r *agentruntime.Runtime, place shellPlace, port int, command string) string {
	t.Helper()
	t.Cleanup(func() { _ = runs.Default.StopChat(context.Background(), r.ProjHex, r.Session.ID) })
	started, err := shellCall(place.context(t.Context()), t, r, map[string]any{"command": command, "run_in_background": true, "ports": []int{port}, "trueshell": place.host})
	if err != nil {
		t.Fatal(err)
	}
	if started["notice"] != nil || started["status"] != "running" {
		t.Fatalf("started=%v", started)
	}
	return started["runId"].(string)
}

func sandboxOf(t *testing.T, r *agentruntime.Runtime) shellPlace {
	t.Helper()
	place := shellPlaces(r.ProjRoot)[0]
	requireSandbox(t, place)
	return place
}

func TestBackgroundPortStaysInItsChat(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("the sandbox shares the loopback of the computer")
	}
	for _, address := range []string{"127.0.0.1", "0.0.0.0"} {
		t.Run(address, func(t *testing.T) {
			owner := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
			other := newTurnLoopRuntime(t, &turnScriptBackend{}, &chatstore.Session{ID: "another-chat"}, nil)
			other.ProjRoot = owner.ProjRoot
			place := sandboxOf(t, owner)
			port, otherPort := freePort(t), freePort(t)
			startServer(t, owner, place, port, httpServer(t, port, address))
			startServer(t, other, place, otherPort, httpServer(t, otherPort, address))
			probe := func(r *agentruntime.Runtime, port int) string {
				script := fmt.Sprintf(`Promise.allSettled(['127.0.0.1','[::1]','localhost'].map(h=>fetch('http://'+h+':%d/',{signal:AbortSignal.timeout(4000)}).then(r=>r.text()))).then(all=>{console.log(all.map(r=>r.value||'closed').join());process.exit()})`, port)
				result, err := shellCall(place.context(t.Context()), t, r, map[string]any{"command": nodeCommand(t, script)})
				if err != nil {
					t.Fatal(err)
				}
				return strings.TrimSpace(fmt.Sprint(result["output"]))
			}
			if got := probe(owner, port); !strings.Contains(got, "hello from") {
				t.Fatalf("from its own chat: %q", got)
			}
			if got := probe(other, port); got != "closed,closed,closed" {
				t.Fatalf("from another chat: %q", got)
			}
			if got := probe(owner, otherPort); got != "closed,closed,closed" {
				t.Fatalf("into another chat: %q", got)
			}
			if got := fetchLocal(port, "/"); !strings.HasPrefix(got, "hello from") {
				t.Fatalf("the server is no longer reachable: %q", got)
			}
		})
	}
}

func TestSandboxedCommandReachesAServerOfTheHost(t *testing.T) {
	rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
	sandbox := sandboxOf(t, rt)
	port := freePort(t)
	id := startServer(t, rt, shellPlaces(rt.ProjRoot)[2], port, httpServer(t, port, "127.0.0.1"))
	if result, err := shellCall(sandbox.context(t.Context()), t, rt, map[string]any{"command": httpClient(t, port)}); err != nil || !strings.Contains(fmt.Sprint(result["output"]), "client got hello") {
		t.Fatalf("from the sandbox: %v err=%v", result, err)
	}
	if _, err := callRuntimeTool(t, rt, "activeRuns", map[string]any{"action": "stop", "runId": id}); err != nil {
		t.Fatal(err)
	}
}

func TestStoppingAShellEndsItsChildren(t *testing.T) {
	for _, place := range shellPlaces("") {
		t.Run(place.name, func(t *testing.T) {
			requireSandbox(t, place)
			rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
			place.policy.Root = rt.ProjRoot
			port := freePort(t)
			child := fmt.Sprintf(`require('http').createServer((q,r)=>r.end('hello from the child')).listen(%d,'127.0.0.1')`, port)
			parent := fmt.Sprintf(`require('child_process').spawn(process.execPath,['-e',atob('%s')],{detached:%t,stdio:'ignore'}).unref();setInterval(()=>{},1000)`, base64.StdEncoding.EncodeToString([]byte(child)), runtime.GOOS == "windows")
			pythonChild := fmt.Sprintf(`import http.server as h
class Child(h.BaseHTTPRequestHandler):
 def do_GET(q): q.send_response(200); q.end_headers(); q.wfile.write(b'hello from the child')
h.HTTPServer(('127.0.0.1',%d),Child).serve_forever()`, port)
			pythonParent := fmt.Sprintf(`import base64,subprocess,sys,time; subprocess.Popen([sys.executable,'-c',base64.b64decode('%s').decode()]); time.sleep(1000)`, base64.StdEncoding.EncodeToString([]byte(pythonChild)))
			id := startServer(t, rt, place, port, serverCommand(t, parent, pythonParent))
			if got := fetchLocal(port, "/"); got != "hello from the child" {
				t.Fatalf("from the browser: %q", got)
			}
			if _, err := callRuntimeTool(t, rt, "activeRuns", map[string]any{"action": "stop", "runId": id}); err != nil {
				t.Fatal(err)
			}
			waitClosed(t, port)
			for _, address := range []string{"127.0.0.1", "[::1]"} {
				listener, err := net.Listen("tcp", fmt.Sprintf("%s:%d", address, port))
				if err != nil && address == "127.0.0.1" {
					t.Fatalf("the port is still taken: %v", err)
				} else if err == nil {
					_ = listener.Close()
				}
			}
		})
	}
}
