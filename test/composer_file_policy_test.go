package test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestComposerFileAccessPolicy(t *testing.T) {
	compiled := config.CompiledAgentPermissionPolicy()
	for request, expected := range map[string]string{"": "workspace", "none": "none", "workspace": "workspace"} {
		if got, err := compiled.ResolveFileAccess(request); err != nil || got != expected {
			t.Fatalf("resolve %q = %q, %v; want %q", request, got, err, expected)
		}
	}
	for _, request := range []string{"user", "system", "unexpected"} {
		if _, err := compiled.ResolveFileAccess(request); err == nil {
			t.Fatalf("accepted %q above or outside compiled policy", request)
		}
	}
	expanded := compiled
	expanded.MaxFiles = "user"
	if got, err := expanded.ResolveFileAccess("user"); err != nil || got != "user" {
		t.Fatalf("resolve with a higher authorized maximum = %q, %v", got, err)
	}
	if got, err := expanded.ResolveFileAccess(""); err != nil || got != "workspace" {
		t.Fatalf("higher maximum changed the default: %q, %v", got, err)
	}
}

func TestDaemonRejectsComposerFileAccessAbovePolicy(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	projectID, chatID := createServerTestChat(t, server.URL)
	endpoint := server.URL + "/__solomon/projects/" + projectID + "/chats/" + chatID + "/messages"
	level, expected := "system", "authorized maximum"
	if agentpermissions.Active().MaxFiles == "system" {
		level, expected = "invalid", "unknown file access"
	}
	response := postJSONForServerTest(t, endpoint, map[string]string{"content": "check policy", "fileAccess": level})
	var result struct{ Error string }
	decodeServerTestJSON(t, response, &result)
	if response.StatusCode != http.StatusBadRequest || !strings.Contains(result.Error, expected) {
		t.Fatalf("untrusted request was not rejected by the policy: HTTP %d, %q", response.StatusCode, result.Error)
	}
}
