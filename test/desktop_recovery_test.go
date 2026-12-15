package test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestDesktopProxyRestartsUnavailableDaemonForReads(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("chat")) }))
	defer daemon.Close()
	closed := httptest.NewServer(nil)
	stale := closed.URL
	closed.Close()
	if err := serverruntime.SaveState(serverruntime.State{PID: 1234, URL: stale}); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	serverruntime.SetDesktopRecovery(func(context.Context) error {
		calls.Add(1)
		return serverruntime.SaveState(serverruntime.State{PID: 5678, URL: daemon.URL})
	})
	defer serverruntime.SetDesktopRecovery(nil)
	proxy := httptest.NewServer(serverruntime.DesktopProxy())
	defer proxy.Close()
	request, _ := http.NewRequest(http.MethodGet, proxy.URL+"/__solomon/projects/a/chats/b", nil)
	request.Header.Set("Origin", "wails://wails")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "chat" || calls.Load() != 1 {
		t.Fatalf("read was not recovered: status=%s body=%s calls=%d", response.Status, body, calls.Load())
	}
}

func TestDesktopProxyErrorsKeepCORSHeaders(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	serverruntime.SetDesktopRecovery(func(context.Context) error { return errors.New("start failed") })
	defer serverruntime.SetDesktopRecovery(nil)
	proxy := httptest.NewServer(serverruntime.DesktopProxy())
	defer proxy.Close()
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		request, _ := http.NewRequest(method, proxy.URL+"/__solomon/projects/a/chats/b", strings.NewReader(""))
		if method == http.MethodPost {
			request.Body = io.NopCloser(strings.NewReader("{}"))
			request.ContentLength = 2
		}
		request.Header.Set("Origin", "http://wails.localhost")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		var payload map[string]string
		_ = json.NewDecoder(response.Body).Decode(&payload)
		response.Body.Close()
		if response.StatusCode != http.StatusServiceUnavailable || response.Header.Get("Access-Control-Allow-Origin") != "http://wails.localhost" || !strings.Contains(payload["error"], "Solomon daemon is unavailable") {
			t.Fatalf("%s error hidden from WebView: status=%s headers=%v payload=%v", method, response.Status, response.Header, payload)
		}
	}
}
