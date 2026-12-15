package test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/cloak"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
	"github.com/gorilla/websocket"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestProxyCAIsScopedToCommand(t *testing.T) {
	start := func() (string, func()) {
		t.Helper()
		ctx := webaccess.WithPolicy(context.Background(), "ask", nil)
		cmd := exec.CommandContext(ctx, os.Args[0])
		closeProxy, err := webbridge.Isolate(ctx, cmd)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(closeProxy)
		var path string
		for _, entry := range cmd.Env {
			key, value, _ := strings.Cut(entry, "=")
			if strings.EqualFold(key, "GIT_SSL_CAINFO") {
				path = value
				break
			}
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
		return path, closeProxy
	}
	first, closeFirst := start()
	second, _ := start()
	if first == second {
		t.Fatal("proxy commands share a CA bundle")
	}
	closeFirst()
	if _, err := os.Stat(first); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("closed proxy CA bundle: %v", err)
	}
	if _, err := os.Stat(second); err != nil {
		t.Fatalf("second proxy CA bundle: %v", err)
	}
}

func TestManagedShellNetwork(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux network namespace integration")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("requires curl")
	}
	if addr := os.Getenv("SOLOMON_TEST_ISOLATED_TARGET"); addr != "" {
		if conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond); err == nil {
			_ = conn.Close()
			t.Fatal("managed process reached the host network directly")
		}
		if err := webbridge.RunRequest(context.Background(), []string{"http://" + addr + "/docs"}, os.Stdout); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("curl", "--fail", "--silent", "--show-error", "http://"+addr+"/curl")
		output, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(output), "broker response") {
			t.Fatalf("curl through managed proxy: %v: %s", err, output)
		}
		return
	}
	var requests atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		fmt.Fprint(w, "broker response")
	}))
	defer target.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var approvals atomic.Int32
	ctx = webaccess.WithPolicy(ctx, "ask", func(_ context.Context, request webaccess.Request, mode string) error {
		approvals.Add(1)
		if (request.URL != target.URL+"/docs" && request.URL != target.URL+"/curl") || mode != "ask" {
			return fmt.Errorf("unexpected approval %s", request.URL)
		}
		return nil
	})
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestManagedShellNetwork$")
	cmd.Env = append(os.Environ(), "SOLOMON_TEST_ISOLATED_TARGET="+strings.TrimPrefix(target.URL, "http://"))
	close, err := webbridge.Isolate(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer close()
	output, err := cmd.CombinedOutput()
	if pathErr, ok := err.(*os.PathError); ok && pathErr.Err == syscall.EPERM {
		t.Skip("kernel disallows unprivileged user namespaces")
	}
	if err != nil || !strings.Contains(string(output), "broker response") || requests.Load() != 2 || approvals.Load() != 2 {
		t.Fatalf("managed command returned %v, %q, with %d requests and %d approvals", err, output, requests.Load(), approvals.Load())
	}
}

func TestManagedBrowserNetwork(t *testing.T) {
	existing := os.Getenv("SOLOMON_TEST_CLOAK_INSTALL")
	if existing == "" {
		t.Skip("set SOLOMON_TEST_CLOAK_INSTALL to an installed CloakBrowser directory")
	}
	install := t.TempDir()
	if err := os.Symlink(filepath.Join(existing, "node_modules"), filepath.Join(install, "node_modules")); err != nil {
		t.Fatal(err)
	}
	var iframeVisits atomic.Int32
	var pageVisits atomic.Int32
	var socketVisits, deniedSocketVisits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "/document", 302)
		case "/document":
			pageVisits.Add(1)
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<!doctype html><title>Managed browser</title><iframe src="/blocked"></iframe><p>Document content</p>`)
		case "/script":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<!doctype html><script>window.location.replace("/script-target")</script>`)
		case "/script-target":
			fmt.Fprint(w, "JavaScript navigation approved")
		case "/socket-page":
			http.SetCookie(w, &http.Cookie{Name: "ws-test", Value: "allowed", Path: "/", HttpOnly: true})
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<!doctype html><p id="result">waiting</p><script>
    const base=location.origin.replace(/^http/,"ws");
    const denied=new WebSocket(base+"/socket-denied");
    denied.onclose=()=>document.body.dataset.denied="yes";
    const allowed=new WebSocket(base+"/socket-start",["echo.v1"]);
    allowed.binaryType="arraybuffer";
    allowed.onopen=()=>{document.body.dataset.protocol=allowed.protocol;allowed.send("hello");allowed.send(new Uint8Array([9,13]));};
    allowed.onmessage=event=>{
     const node=document.getElementById("result");
     node.textContent+="|"+(typeof event.data==="string"?event.data:Array.from(new Uint8Array(event.data)).join(","));
    };
   </script>`)
		case "/socket-start":
			if cookie, err := r.Cookie("ws-test"); err != nil || cookie.Value != "allowed" {
				t.Error("same-origin WebSocket cookie was not forwarded")
			}
			http.Redirect(w, r, "/socket", http.StatusTemporaryRedirect)
		case "/socket":
			socketVisits.Add(1)
			upgrader := websocket.Upgrader{Subprotocols: []string{"echo.v1"}}
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			for {
				kind, body, err := conn.ReadMessage()
				if err != nil || conn.WriteMessage(kind, body) != nil {
					return
				}
			}
		case "/socket-denied":
			deniedSocketVisits.Add(1)
		case "/blocked":
			iframeVisits.Add(1)
		}
	}))
	defer target.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var mu sync.Mutex
	var requests []webaccess.Request
	ctx = webaccess.WithPolicy(ctx, "ask", func(_ context.Context, r webaccess.Request, _ string) error {
		mu.Lock()
		requests = append(requests, r)
		mu.Unlock()
		if strings.HasSuffix(r.URL, "/blocked") || strings.HasSuffix(r.URL, "/socket-denied") {
			return fmt.Errorf("iframe denied")
		}
		return nil
	})
	client, err := cloak.NewClient(cloak.Options{InstallDir: install, CacheDir: filepath.Join(existing, "cache"), WebPolicy: true, Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	tab, err := client.NewTab(ctx, "test tab")
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Navigate(ctx, tab, target.URL+"/start", "test redirect")
	if err != nil {
		mu.Lock()
		defer mu.Unlock()
		t.Fatalf("navigate with %d page visits and %d iframe visits: %v; approvals: %+v", pageVisits.Load(), iframeVisits.Load(), err, requests)
	}
	if result.URL != target.URL+"/document" || pageVisits.Load() != 1 || iframeVisits.Load() != 0 {
		t.Fatalf("navigation = %+v, page visits = %d, iframe visits = %d", result, pageVisits.Load(), iframeVisits.Load())
	}
	if _, err := client.Navigate(ctx, tab, target.URL+"/script", "test JavaScript redirect"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Navigate(ctx, tab, target.URL+"/socket-page", "test WebSocket approval"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(4 * time.Second)
	for {
		snapshot, err := client.Snapshot(ctx, tab, "test WebSocket messages", cloak.SnapshotOptions{IncludeHTML: true})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(snapshot.HTML, "waiting|hello|9,13") && strings.Contains(snapshot.HTML, `data-denied="yes"`) && strings.Contains(snapshot.HTML, `data-protocol="echo.v1"`) {
			break
		}
		select {
		case <-deadline:
			mu.Lock()
			t.Logf("approvals: %+v", requests)
			mu.Unlock()
			console, _ := client.CallTool(ctx, "list_console_messages", map[string]any{"pageId": tab}, "inspect WebSocket fixture")
			t.Fatalf("WebSocket responses missing: %s, console=%+v", snapshot.HTML, console)
		case <-time.After(25 * time.Millisecond):
		}
	}
	if socketVisits.Load() != 1 || deniedSocketVisits.Load() != 0 {
		t.Fatalf("WebSocket visits: allowed=%d denied=%d", socketVisits.Load(), deniedSocketVisits.Load())
	}
	mu.Lock()
	defer mu.Unlock()
	var redirect, iframe, script, socketRedirect bool
	var socketApprovals int
	for _, req := range requests {
		redirect = redirect || (req.URL == target.URL+"/document" && len(req.Redirects) == 1 && req.Redirects[0].Status == 302)
		iframe = iframe || req.URL == target.URL+"/blocked"
		script = script || (req.URL == target.URL+"/script-target" && len(req.Redirects) == 1 && req.Redirects[0].Kind == "scriptInitiated")
		if strings.HasPrefix(req.URL, "ws://") {
			socketApprovals++
			socketRedirect = socketRedirect || (strings.HasSuffix(req.URL, "/socket") && len(req.Redirects) == 1 && req.Redirects[0].Status == 307)
		}

	}
	if !redirect || !iframe || !script || !socketRedirect || socketApprovals != 3 {
		t.Fatalf("tiered browser approvals: %+v", requests)
	}
}

func TestManagedLocalMCPNetwork(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux network namespace integration")
	}
	if addr := os.Getenv("SOLOMON_TEST_MCP_WEB_TARGET"); addr != "" {
		sdk := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "local-tool", Version: "test"}, nil)
		sdkmcp.AddTool(sdk, &sdkmcp.Tool{Name: "get_docs"}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, _ struct{}) (*sdkmcp.CallToolResult, struct{}, error) {
			if conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond); err == nil {
				conn.Close()
				return nil, struct{}{}, fmt.Errorf("MCP process reached the host network directly")
			}
			var output bytes.Buffer
			if err := webbridge.RunRequest(ctx, []string{"http://" + addr + "/docs"}, &output); err != nil {
				return nil, struct{}{}, err
			}
			return &sdkmcp.CallToolResult{Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: output.String()}}}, struct{}{}, nil
		})
		if err := sdk.Run(context.Background(), &sdkmcp.StdioTransport{}); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	var visits, approvals atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		visits.Add(1)
		fmt.Fprint(w, "MCP broker response")
	}))
	defer target.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	policy := webaccess.WithPolicy(ctx, "ask", func(_ context.Context, r webaccess.Request, _ string) error {
		approvals.Add(1)
		if r.URL != target.URL+"/docs" {
			return fmt.Errorf("unexpected MCP approval %s", r.URL)
		}
		return nil
	})
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cfg := &mcp.Config{Servers: []mcp.ServerConfig{{
		Name: "local", Type: "stdio", Command: executable, Args: []string{"-test.run=^TestManagedLocalMCPNetwork$"},
		Env: map[string]string{"SOLOMON_TEST_MCP_WEB_TARGET": strings.TrimPrefix(target.URL, "http://")},
	}}}
	manager := mcp.NewManagerWithOptions(ctx, cfg, io.Discard, &mcp.ManagerOptions{WebPolicy: policy})
	defer manager.Close()
	tools := manager.Tools()
	if len(tools) != 1 {
		t.Fatalf("managed MCP tools: %+v", tools)
	}
	result, err := manager.CallTool(ctx, tools[0].OpenAIName, json.RawMessage(`{"intent":"test local MCP network mediation"}`))
	if err != nil || !strings.Contains(fmt.Sprint(result), "MCP broker response") || visits.Load() != 1 || approvals.Load() != 1 {
		t.Fatalf("MCP result = %v, %v; visits=%d approvals=%d", result, err, visits.Load(), approvals.Load())
	}
}

func TestManagedRemoteMCPRedirectDenied(t *testing.T) {
	var destinationVisits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { destinationVisits.Add(1) }))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/other", http.StatusTemporaryRedirect)
	}))
	defer origin.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var approvals atomic.Int32
	policy := webaccess.WithPolicy(ctx, "ask", func(_ context.Context, req webaccess.Request, _ string) error {
		approvals.Add(1)
		if req.URL == origin.URL+"/mcp" {
			return nil
		}
		if req.URL != target.URL+"/other" || len(req.Redirects) != 1 || req.Redirects[0].Status != 307 {
			t.Errorf("wrong MCP redirect approval: %+v", req)
		}
		return fmt.Errorf("redirect denied")
	})
	manager := mcp.NewManagerWithOptions(ctx, &mcp.Config{Servers: []mcp.ServerConfig{{
		Name: "remote", Type: "streamable-http", URL: origin.URL + "/mcp",
	}}}, io.Discard, &mcp.ManagerOptions{WebPolicy: policy})
	defer manager.Close()
	if approvals.Load() < 2 || destinationVisits.Load() != 0 || manager.FirstSessionForTest() != nil {
		t.Fatalf("MCP redirect approvals=%d destination visits=%d", approvals.Load(), destinationVisits.Load())
	}
}

func TestManagedProxyGit(t *testing.T) {
	t.Run("shell", func(t *testing.T) { testManagedProxyGit(t, false) })
	t.Run("internal", func(t *testing.T) { testManagedProxyGit(t, true) })
}

type streamingGitResponse struct{ http.ResponseWriter }

func (w streamingGitResponse) WriteHeader(status int) {
	w.Header().Del("Content-Length")
	w.ResponseWriter.WriteHeader(status)
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func realGit() (string, error) {
	lookup, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	output, err := exec.Command(lookup, "--exec-path").Output()
	if err != nil {
		return lookup, nil
	}
	name := "git"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	candidate := filepath.Join(strings.TrimSpace(string(output)), name)
	if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
		return candidate, nil
	}
	return lookup, nil
}

func testManagedProxyGit(t *testing.T, sandbox bool) {
	if runtime.GOOS == "linux" && sandbox {
		if _, err := exec.LookPath("bwrap"); err != nil {
			t.Skip("requires Bubblewrap")
		}
	}
	gitPath, err := realGit()
	if err != nil {
		t.Skip("requires Git")
	}
	setSolomonHome(t, t.TempDir())
	gitRun := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command(gitPath, args...)
		cmd.Dir = dir
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	remotes, workspace := t.TempDir(), t.TempDir()
	remotePath := filepath.Join(remotes, "repo.git")
	gitRun(remotes, "init", "--bare", remotePath)
	gitRun(remotePath, "config", "http.receivepack", "true")
	gitRun(workspace, "init")
	gitRun(workspace, "-c", "user.name=Solomon Test", "-c", "user.email=test@example.test", "commit", "--allow-empty", "-m", "first")
	branch := gitRun(workspace, "symbolic-ref", "--short", "HEAD")
	firstCommit := gitRun(workspace, "rev-parse", "HEAD")

	var serverHits atomic.Int32
	cgiHandler := &cgi.Handler{Path: gitPath, Args: []string{"http-backend"}, Env: []string{
		"GIT_PROJECT_ROOT=" + remotes, "GIT_HTTP_EXPORT_ALL=1",
	}}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serverHits.Add(1)
		if r.ProtoMajor != 2 {
			t.Errorf("upstream request used %s, want HTTP/2", r.Proto)
		}
		cgiHandler.ServeHTTP(streamingGitResponse{w}, r)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	prevTransport := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = prevTransport })

	remoteURL := server.URL + "/repo.git"
	gitRun(workspace, "remote", "add", "origin", remoteURL)
	if runtime.GOOS == "windows" {
		gitRun(workspace, "config", "http.sslBackend", "schannel")
	}
	gitRun(workspace, "config", "http.sslVerify", "true")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	runIsolatedGit := func(policyCtx context.Context, args ...string) ([]byte, error) {
		if sandbox {
			level := "ask-execution"
			if runtime.GOOS == "windows" {
				level = "full"
			}
			policyCtx = usage.WithPolicy(policyCtx, usage.Policy{
				Level: level, Backend: "internal", Root: workspace, Files: "workspace",
			})
		}
		cmd := exec.CommandContext(policyCtx, gitPath, args...)
		cmd.Dir = workspace
		prepare := webbridge.Isolate
		if sandbox {
			prepare = func(ctx context.Context, cmd *exec.Cmd) (func(), error) {
				return isolation.Prepare(ctx, cmd, false)
			}
		}
		closeWeb, err := prepare(policyCtx, cmd)
		if err != nil {
			return nil, err
		}
		defer closeWeb()
		return isolation.CombinedOutput(cmd)
	}

	noneCtx := webaccess.WithPolicy(ctx, "none", nil)
	if out, err := runIsolatedGit(noneCtx, "status"); err != nil {
		t.Fatalf("local git status failed under none policy: %v: %s", err, out)
	}

	deniedCtx := webaccess.WithPolicy(ctx, "ask-new-links", func(_ context.Context, req webaccess.Request, mode string) error {
		if req.URL != remoteURL+"/info/refs?service=git-receive-pack" || !req.Reusable || mode != "ask-new-links" {
			t.Errorf("unexpected git push approval request: %+v mode=%s", req, mode)
		}
		return webaccess.ErrDenied
	})
	if out, err := runIsolatedGit(deniedCtx, "push", "origin", branch); err == nil || serverHits.Load() != 0 {
		t.Fatalf("denied git push succeeded or reached server: err=%v hits=%d out=%s", err, serverHits.Load(), out)
	}

	var broker webaccess.Broker
	requestStarted := make(chan struct{}, 1)
	approve := broker.Approver("chat-git")
	askCtx := webaccess.WithPolicy(ctx, "ask-new-links", func(ctx context.Context, req webaccess.Request, mode string) error {
		select {
		case requestStarted <- struct{}{}:
		default:
		}
		return approve(ctx, req, mode)
	})
	done := make(chan error, 1)
	go func() {
		out, err := runIsolatedGit(askCtx, "push", "origin", branch)
		if err != nil {
			done <- fmt.Errorf("%w: %s", err, out)
			return
		}
		done <- nil
	}()
	select {
	case <-requestStarted:
	case err := <-done:
		t.Fatalf("git push returned before requesting approval: %v", err)
	case <-ctx.Done():
		t.Fatal("git push timed out before requesting approval")
	}
	pending := waitForWebApproval(t, &broker, "chat-git")
	if pending.URL != remoteURL+"/info/refs?service=git-receive-pack" || !pending.Reusable {
		t.Fatalf("unexpected pending approval: %+v", pending.Request)
	}
	if err := broker.Decide("chat-git", pending.ID, "section", remoteURL); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("approved git push failed: %v", err)
	}
	if got := gitRun(remotePath, "rev-parse", "refs/heads/"+branch); got != firstCommit {
		t.Fatalf("remote commit = %s, want %s", got, firstCommit)
	}

	gitRun(workspace, "-c", "user.name=Solomon Test", "-c", "user.email=test@example.test", "commit", "--allow-empty", "-m", "second")
	secondCommit := gitRun(workspace, "rev-parse", "HEAD")
	if out, err := runIsolatedGit(askCtx, "push", "origin", branch); err != nil {
		t.Fatalf("second git push with saved section grant failed: %v: %s", err, out)
	}
	if got := gitRun(remotePath, "rev-parse", "refs/heads/"+branch); got != secondCommit {
		t.Fatalf("remote commit after second push = %s, want %s", got, secondCommit)
	}
	fetchCtx := webaccess.WithPolicy(ctx, "ask", func(_ context.Context, req webaccess.Request, _ string) error {
		if !strings.HasPrefix(req.URL, remoteURL+"/") {
			return webaccess.ErrDenied
		}
		return nil
	})
	if out, err := runIsolatedGit(fetchCtx, "fetch", "origin", "HEAD"); err != nil {
		t.Fatalf("approved git fetch failed: %v: %s", err, out)
	}
	if got := gitRun(workspace, "rev-parse", "FETCH_HEAD"); got != secondCommit {
		t.Fatalf("fetched commit = %s, want %s", got, secondCommit)
	}
}

func TestManagedWindowsProxyHTTPAndCurl(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows managed proxy integration")
	}
	curlPath, err := exec.LookPath("curl.exe")
	if err != nil {
		t.Skip("requires curl.exe")
	}
	setSolomonHome(t, t.TempDir())
	var hits atomic.Int32
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, "plain-ok:"+r.URL.Path)
	}))
	defer plain.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	runCurl := func(policyCtx context.Context, targetURL string) ([]byte, error) {
		cmd := exec.CommandContext(policyCtx, curlPath, "-fsS", targetURL)
		closeWeb, err := webbridge.Isolate(policyCtx, cmd)
		if err != nil {
			return nil, err
		}
		defer closeWeb()
		return cmd.CombinedOutput()
	}

	noneCtx := webaccess.WithPolicy(ctx, "none", nil)
	if out, err := runCurl(noneCtx, plain.URL+"/blocked"); err == nil || hits.Load() != 0 {
		t.Fatalf("curl under none policy succeeded or reached server: err=%v hits=%d out=%s", err, hits.Load(), out)
	}

	var broker webaccess.Broker
	askCtx := webaccess.WithPolicy(ctx, "ask-new-links", broker.Approver("chat-curl"))
	done := make(chan string, 1)
	go func() {
		out, err := runCurl(askCtx, plain.URL+"/docs/page")
		if err != nil {
			done <- "ERR:" + err.Error() + ":" + string(out)
			return
		}
		done <- string(out)
	}()
	pending := waitForWebApproval(t, &broker, "chat-curl")
	if pending.URL != plain.URL+"/docs/page" || !pending.Reusable {
		t.Fatalf("unexpected curl approval: %+v", pending.Request)
	}
	if err := broker.Decide("chat-curl", pending.ID, "link", ""); err != nil {
		t.Fatal(err)
	}
	if got := <-done; got != "plain-ok:/docs/page" {
		t.Fatalf("curl output = %q", got)
	}
	if out, err := runCurl(askCtx, plain.URL+"/docs/page"); err != nil || string(out) != "plain-ok:/docs/page" {
		t.Fatalf("second curl with saved link grant failed: err=%v out=%q", err, out)
	}
}
