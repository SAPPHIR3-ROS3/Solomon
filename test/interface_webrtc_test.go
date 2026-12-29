package test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	guibundle "github.com/SAPPHIR3-ROS3/Solomon/v2026/gui"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func requireWebRTCBlocked(t *testing.T, handler http.Handler) {
	t.Helper()
	for _, path := range []string{"/", "/settings"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		values := response.Header().Values("Connection-Allowlist")
		if len(values) != 1 || !strings.Contains(values[0], ";webrtc=block") || !strings.HasPrefix(values[0], "(\"*://*:*/*\")") {
			t.Errorf("GET %s Connection-Allowlist = %q", path, values)
		}
	}
}

func TestInterfaceTurnsWebRTCOff(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	page := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html>") })
	requireWebRTCBlocked(t, serverruntime.NewDevelopmentFrontendForTest(serverruntime.State{Mode: "dev"}, page))
	if !guibundle.Ready() {
		t.Skip("frontend has not been bundled")
	}
	requireWebRTCBlocked(t, serverruntime.DesktopFrontend())
}
