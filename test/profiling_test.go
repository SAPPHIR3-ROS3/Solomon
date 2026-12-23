package test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon/debug"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/profiling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestProfiling_commandSavesEveryKind(t *testing.T) {
	_, stop := startServerForTest(t, server.Options{})
	defer stop()
	defer contendProfiledLock(2)()
	directory := filepath.Join(t.TempDir(), "profiles")
	var output bytes.Buffer
	args := []string{"profile", "--cpu", "1s", "--block", "1s", "--mutex", "1s", "--heap", "--allocs", "--goroutine", "--output", directory}
	if err := debug.Run(context.Background(), args, &output); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"cpu", "block", "mutex", "heap", "allocs", "goroutine"} {
		files, _ := filepath.Glob(filepath.Join(directory, "solomon-"+kind+"-*.pprof"))
		if len(files) != 1 || !strings.Contains(output.String(), files[0]) {
			t.Fatalf("%s files = %v, output:\n%s", kind, files, output.String())
		}
		report, err := exec.Command("go", "tool", "pprof", "-top", files[0]).CombinedOutput()
		if err != nil {
			t.Fatalf("%s profile is unreadable: %v\n%s", kind, err, report)
		}
		if (kind == "block" || kind == "mutex") && !strings.Contains(string(report), "contendProfiledLock") {
			t.Fatalf("%s profile misses the contended lock:\n%s", kind, report)
		}
	}
}

func TestProfiling_locksPicksUsefulProfile(t *testing.T) {
	_, stop := startServerForTest(t, server.Options{})
	defer stop()
	for _, item := range []struct {
		workers int
		kind    string
		focused bool
	}{{2, "mutex", false}, {16, "block", true}} {
		t.Run(item.kind, func(t *testing.T) {
			defer contendProfiledLock(item.workers)()
			time.Sleep(50 * time.Millisecond)
			directory := t.TempDir()
			var output bytes.Buffer
			if err := debug.Run(context.Background(), []string{"profile", "--locks", "1s", "--output", directory}, &output); err != nil {
				t.Fatal(err)
			}
			files, _ := filepath.Glob(filepath.Join(directory, "solomon-"+item.kind+"-*.pprof"))
			if len(files) != 1 || strings.Contains(output.String(), "-focus=") != item.focused {
				t.Fatalf("files = %v, output:\n%s", files, output.String())
			}
			report, err := exec.Command("go", "tool", "pprof", "-top", "-focus=sync.*Mutex", files[0]).CombinedOutput()
			if err != nil || !strings.Contains(string(report), "contendProfiledLock") {
				traces, tracesErr := exec.Command("go", "tool", "pprof", "-traces", files[0]).CombinedOutput()
				t.Fatalf("%s profile misses the contended lock: %v\n%s\nall stacks: %v\n%s", item.kind, err, report, tracesErr, traces)
			}
		})
	}
}

func TestProfiling_firstCaptureKeepsInlinedCalls(t *testing.T) {
	const output = "SOLOMON_TEST_FIRST_PROFILE"
	if path := os.Getenv(output); path != "" {
		contention := make(chan func(), 1)
		time.AfterFunc(200*time.Millisecond, func() { contention <- contendProfiledLock(2) })
		response := httptest.NewRecorder()
		server.HandleProfile(response, localProfileRequest(strings.TrimSuffix(filepath.Base(path), ".pprof"), "seconds=1"))
		(<-contention)()
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", response.Code, response.Body)
		}
		if err := os.WriteFile(path, response.Body.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	for kind, call := range map[string]string{"mutex": "sync.(*Mutex).Unlock", "block": "sync.(*Mutex).Lock", "locks": "sync.(*Mutex)."} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), kind+".pprof")
			child := exec.Command(os.Args[0], "-test.run=^TestProfiling_firstCaptureKeepsInlinedCalls$")
			child.Env = append(os.Environ(), output+"="+path)
			if result, err := child.CombinedOutput(); err != nil {
				t.Fatalf("capture failed: %v\n%s", err, result)
			}
			traces, err := exec.Command("go", "tool", "pprof", "-traces", path).CombinedOutput()
			if err != nil || !strings.Contains(string(traces), call) || !strings.Contains(string(traces), "contendProfiledLock") {
				t.Fatalf("%s profile misses %s: %v\n%s", kind, call, err, traces)
			}
		})
	}
}

func contendProfiledLock(count int) func() {
	done := make(chan struct{})
	var workers sync.WaitGroup
	var contended sync.Mutex
	for range count {
		workers.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
					contended.Lock()
					time.Sleep(time.Millisecond)
					contended.Unlock()
				}
			}
		})
	}
	return func() {
		close(done)
		workers.Wait()
	}
}

func TestProfiling_onlyLocalHost(t *testing.T) {
	for name, change := range map[string]func(*http.Request){
		"remote address": func(r *http.Request) { r.RemoteAddr = "192.168.1.20:5000" },
		"remote host":    func(r *http.Request) { r.Host = "solomon.example.ts.net" },
		"foreign origin": func(r *http.Request) { r.Header.Set("Origin", "https://untrusted.example") },
		"foreign page":   func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
	} {
		t.Run(name, func(t *testing.T) {
			request := localProfileRequest("goroutine", "")
			change(request)
			response := httptest.NewRecorder()
			server.HandleProfile(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("status = %d", response.Code)
			}
		})
	}
	response := httptest.NewRecorder()
	server.HandleProfile(response, localProfileRequest("goroutine", ""))
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("local request: %d %v", response.Code, response.Header())
	}
}

func TestProfiling_rejectsInvalidRequests(t *testing.T) {
	for _, item := range []struct {
		kind, query string
		status      int
	}{
		{"cmdline", "", http.StatusNotFound},
		{"heap", "seconds=5", http.StatusBadRequest},
		{"cpu", "seconds=0", http.StatusBadRequest},
		{"cpu", "seconds=301", http.StatusBadRequest},
		{"mutex", "seconds=abc", http.StatusBadRequest},
	} {
		response := httptest.NewRecorder()
		server.HandleProfile(response, localProfileRequest(item.kind, item.query))
		var failure map[string]string
		if response.Code != item.status || json.Unmarshal(response.Body.Bytes(), &failure) != nil || failure["error"] == "" {
			t.Fatalf("%s?%s: %d %s", item.kind, item.query, response.Code, response.Body)
		}
	}
}

func TestProfiling_oneTimedCaptureUntilCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for ctx.Err() == nil {
			server.HandleProfile(httptest.NewRecorder(), localProfileRequest("block", "seconds=60").WithContext(ctx))
		}
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		probe, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
		response := httptest.NewRecorder()
		server.HandleProfile(response, localProfileRequest("mutex", "seconds=1").WithContext(probe))
		stop()
		if response.Code == http.StatusConflict {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("concurrent capture was not refused")
		}
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("canceled capture is still running")
	}
}

func TestProfiling_commandErrors(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	t.Setenv("SOLOMON_SERVER_PORT", "1")
	for _, item := range []struct {
		args []string
		want string
	}{
		{nil, "usage:"},
		{[]string{"profile", "--disk"}, "unknown option"},
		{[]string{"profile", "--cpu", "soon"}, "invalid duration"},
		{[]string{"profile", "--cpu", "10m"}, "from 1s to 5m"},
		{[]string{"profile", "--heap", "--heap"}, "repeated"},
		{[]string{"profile", "--output"}, "needs a directory"},
		{[]string{"profile", "--heap"}, "not running"},
	} {
		err := debug.Run(context.Background(), item.args, io.Discard)
		if err == nil || !strings.Contains(err.Error(), item.want) {
			t.Fatalf("%v: error = %v, want %q", item.args, err, item.want)
		}
	}
	if files, _ := filepath.Glob("*.pprof"); len(files) != 0 {
		t.Fatalf("unexpected profiles: %v", files)
	}
	old := httptest.NewServer(http.NotFoundHandler())
	defer old.Close()
	if _, _, err := profiling.Fetch(context.Background(), old.URL, "heap", 0); err != profiling.ErrUnsupported {
		t.Fatalf("older daemon: %v", err)
	}
}

func localProfileRequest(kind, query string) *http.Request {
	request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:64000"+profiling.RoutePrefix+kind+"?"+query, nil)
	request.RemoteAddr = "127.0.0.1:5000"
	request.SetPathValue("kind", kind)
	return request
}
