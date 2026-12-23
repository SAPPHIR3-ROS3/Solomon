package windows_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
)

func TestMain(m *testing.M) {
	logging.LogInit(logging.INFO_LOG_LEVEL)
	if len(os.Args) >= 2 && os.Args[1] == "web-proxy-child" {
		os.Exit(webbridge.RunProxyChild(os.Args[2:]))
	}
	if len(os.Args) == 3 && os.Args[1] == hardenedServiceArg {
		os.Exit(runHardenedService(os.Args[2]))
	}
	if len(os.Args) >= 2 && os.Args[1] == "web-ssh" {
		os.Exit(tunnel.RunSSH(os.Args[2:]))
	}
	if len(os.Args) >= 2 && os.Args[1] == "web-connect" {
		if err := tunnel.RunConnect(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if !slices.Contains(os.Args, "--") {
		// The Solomon server prepares the sandbox tool directories at startup;
		// do the same so the first test does not pay for it within its timeout.
		isolation.PrepareTools()
	}
	os.Exit(m.Run())
}

func TestWindowsSandboxWebGateway(t *testing.T) {
	if target := os.Getenv("SOLOMON_TEST_WEB_TARGET"); target != "" {
		if conn, err := net.DialTimeout("tcp", strings.TrimPrefix(target, "http://"), time.Second); err == nil {
			_ = conn.Close()
			t.Fatal("sandbox reached the target directly")
		}
		if err := webbridge.RunRequest(context.Background(), []string{target}, os.Stdout); err != nil {
			t.Fatal(err)
		}
		return
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "broker response")
	}))
	defer target.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	root := t.TempDir()
	t.Setenv("SOLOMON_HOME", t.TempDir())
	ctx = usage.WithPolicy(ctx, usage.Policy{
		Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace",
	})
	ctx = webaccess.WithPolicy(ctx, "ask", func(_ context.Context, req webaccess.Request, _ string) error {
		if req.URL != target.URL+"/" || req.Method != http.MethodGet {
			return fmt.Errorf("unexpected request %s %s", req.Method, req.URL)
		}
		return nil
	})
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestWindowsSandboxWebGateway$")
	cmd.Dir = root
	close, err := isolation.Prepare(ctx, cmd, false, map[string]string{"SOLOMON_TEST_WEB_TARGET": target.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer close()
	out, err := isolation.CombinedOutput(cmd)
	if err != nil || !strings.Contains(string(out), "broker response") {
		t.Fatalf("managed Web request: %v: %s", err, out)
	}
}

func TestWindowsSandboxNativeWebProxy(t *testing.T) {
	curl, err := exec.LookPath("curl.exe")
	if err != nil {
		t.Skip("requires curl")
	}
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, "broker response")
	}))
	defer target.Close()
	root, err := os.MkdirTemp(".", "sandbox-web-workspace-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	root, err = filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SOLOMON_HOME", t.TempDir())
	for _, allow := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ctx = usage.WithPolicy(ctx, usage.Policy{
			Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace",
		})
		var approvals atomic.Int32
		ctx = webaccess.WithPolicy(ctx, "ask", func(_ context.Context, req webaccess.Request, _ string) error {
			approvals.Add(1)
			if req.URL != target.URL+"/resource" || req.Method != http.MethodGet {
				t.Errorf("unexpected request %s %s", req.Method, req.URL)
				return webaccess.ErrDenied
			}
			if !allow {
				return webaccess.ErrDenied
			}
			return nil
		})
		runCurl := func(args ...string) ([]byte, error) {
			cmd := exec.CommandContext(ctx, curl, args...)
			cmd.Dir = root
			close, err := isolation.Prepare(ctx, cmd, false)
			if err != nil {
				t.Fatal(err)
			}
			defer close()
			return isolation.CombinedOutput(cmd)
		}
		if !allow {
			if out, err := runCurl("--noproxy", "*", "--max-time", "2", target.URL+"/resource"); err == nil || hits.Load() != 0 {
				t.Fatalf("direct Web request reached the target: %v: %s (%d hits)", err, out, hits.Load())
			}
		}
		out, err := runCurl("--fail-with-body", "--silent", "--show-error", target.URL+"/resource")
		if got := approvals.Load(); got != 1 {
			t.Fatalf("approval calls = %d, want 1 (allow=%v, err=%v, out=%s)", got, allow, err, out)
		}
		if allow {
			if err != nil || !strings.Contains(string(out), "broker response") || hits.Load() != 1 {
				t.Fatalf("approved Web request: %v: %s (%d hits)", err, out, hits.Load())
			}
		} else if err == nil || hits.Load() != 0 {
			t.Fatalf("denied Web request: %v: %s (%d hits)", err, out, hits.Load())
		}
	}
}

func TestWindowsSandboxHTTPSProxy(t *testing.T) {
	if target := os.Getenv("SOLOMON_TEST_HTTPS_TARGET"); target != "" {
		proxy, err := url.Parse(os.Getenv("HTTPS_PROXY"))
		if err != nil || proxy.Scheme != "http" {
			t.Fatalf("invalid proxy endpoint: %v", err)
		}
		client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}, Timeout: 5 * time.Second}
		req, err := http.NewRequest(http.MethodPost, target, strings.NewReader("original request"))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusCreated || resp.Header.Get("X-Solomon-Test") != "original header" || string(body) != "original response" {
			t.Fatalf("unexpected response: %s %q %q %v", resp.Status, resp.Header.Get("X-Solomon-Test"), body, err)
		}
		return
	}
	var hits atomic.Int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		body, err := io.ReadAll(r.Body)
		if err != nil || r.Method != http.MethodPost || r.URL.RequestURI() != "/resource?a=b" || string(body) != "original request" {
			t.Errorf("unexpected upstream request: %s %s %q %v", r.Method, r.URL, body, err)
		}
		w.Header().Set("X-Solomon-Test", "original header")
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, "original response")
	}))
	defer upstream.Close()
	transport := http.DefaultTransport
	http.DefaultTransport = upstream.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = transport })
	target := upstream.URL + "/resource?a=b"
	root := t.TempDir()
	t.Setenv("SOLOMON_HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var approvals atomic.Int32
	ctx = webaccess.WithPolicy(ctx, "ask", func(_ context.Context, req webaccess.Request, _ string) error {
		approvals.Add(1)
		if req.URL != target || req.Method != http.MethodPost {
			return fmt.Errorf("unexpected approval %s %s", req.Method, req.URL)
		}
		return nil
	})
	ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"})
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestWindowsSandboxHTTPSProxy$")
	cmd.Dir = root
	closeProxy, err := isolation.Prepare(ctx, cmd, false, map[string]string{"SOLOMON_TEST_HTTPS_TARGET": target})
	if err != nil {
		t.Fatal(err)
	}
	defer closeProxy()
	if out, err := isolation.CombinedOutput(cmd); err != nil || approvals.Load() != 1 || hits.Load() != 1 {
		t.Fatalf("proxied HTTPS request: %v approvals=%d hits=%d output=%s", err, approvals.Load(), hits.Load(), out)
	}
}
