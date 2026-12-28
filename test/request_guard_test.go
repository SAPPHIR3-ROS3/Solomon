package test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkpolicy"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func guardedRequest(t *testing.T, method, url, origin, host, body string) int {
	t.Helper()
	request, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	if host != "" {
		request.Host = host
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	return response.StatusCode
}

func TestServerRejectsWritesFromForeignOrigins(t *testing.T) {
	daemon, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	for _, origin := range []string{"https://evil.example", "null"} {
		for _, path := range []string{"/__solomon/rules", "/__solomon/projects", "/_solomon/stop"} {
			if got := guardedRequest(t, http.MethodPost, daemon.URL+path, origin, "", "{\"text\":\"foreign\"}"); got != http.StatusForbidden {
				t.Errorf("POST %s from %s = %d, want 403", path, origin, got)
			}
		}
	}
	if got := guardedRequest(t, http.MethodGet, daemon.URL+"/health", "", "", ""); got != http.StatusOK {
		t.Fatalf("daemon stopped by a foreign origin: %d", got)
	}
	for _, origin := range []string{"", daemon.URL, "wails://wails", "http://wails.localhost"} {
		if got := guardedRequest(t, http.MethodPost, daemon.URL+"/__solomon/rules", origin, "", "{\"text\":\"trusted\"}"); got >= 400 {
			t.Errorf("POST from trusted origin %q = %d", origin, got)
		}
	}
}

func TestServerRejectsUnknownHostNames(t *testing.T) {
	daemon, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	const proxy = "solomon.example.com"
	for _, path := range []string{"/", "/health", "/__solomon/projects", "/__solomon/terminal"} {
		if got := guardedRequest(t, http.MethodGet, daemon.URL+path, "http://"+proxy, proxy, ""); got != http.StatusForbidden {
			t.Errorf("GET %s with an unknown host = %d, want 403", path, got)
		}
	}
	if got := guardedRequest(t, http.MethodPatch, daemon.URL+"/__solomon/allowed-hosts", "", "", "{\"host\":\"Solomon.Example.com\",\"allowed\":true}"); got != http.StatusOK {
		t.Fatalf("allow host = %d", got)
	}
	if got := guardedRequest(t, http.MethodPost, daemon.URL+"/__solomon/rules", "https://"+proxy, proxy, "{\"text\":\"proxy\"}"); got >= 400 {
		t.Fatalf("write through the allowed proxy = %d", got)
	}
	if err := networkpolicy.SetHostname(proxy, false); err != nil {
		t.Fatal(err)
	}
	if got := guardedRequest(t, http.MethodGet, daemon.URL+"/health", "", proxy, ""); got != http.StatusForbidden {
		t.Fatalf("removed host = %d, want 403", got)
	}
}

func TestKnownHostnames(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost:64000": true, "127.0.0.1:64000": true, "[::1]:64000": true, "[::1]": true, "192.0.2.4": true,
		"server:64000": true, "node.example.ts.net": true, "wails.localhost": true, "proxy.example.com.:443": true,
		"evil.example": false, "127.0.0.1.evil.example": false, "ts.net.evil.example": false, "evilts.net": false, "": false,
	} {
		policy := networkpolicy.Policy{AllowedHosts: []string{"proxy.example.com"}}
		if got := policy.KnownHostname(host); got != want {
			t.Errorf("KnownHostname(%q) = %v, want %v", host, got, want)
		}
	}
	setSolomonHome(t, t.TempDir())
	for _, invalid := range []string{"", "127.0.0.1", "https://example.com", "*.example.com", "a b"} {
		if err := networkpolicy.SetHostname(invalid, true); err == nil {
			t.Errorf("SetHostname accepted %q", invalid)
		}
	}
}
