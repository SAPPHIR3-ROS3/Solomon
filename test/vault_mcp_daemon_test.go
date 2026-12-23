//go:build windows || linux || darwin

package test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// The daemon and another process share this test process, so the relay backend
// is installed only after the daemon handler exists.
func TestMCPSecretsThroughDaemon(t *testing.T) {
	upstream := tokenServer(t)
	path := writeMCP(t, `{"mcpServers":{"web":{"url":"`+upstream.URL+`","headers":{"Authorization":"Bearer real"}},"local":{"command":"x","env":{"K":"stdio-value"}}}}`)
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "config.toml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	client := vaultClient(vaultsvc.NewService(), vaultsvc.Caller{User: "me", Dir: t.TempDir()})
	daemon := httptest.NewServer(server.SecretsHandlerForTest(client))
	defer daemon.Close()
	server.SetDaemonForTest(daemon.URL)
	networkhttp.SecretRelay = server.RelaySecretRequest
	mcp.AlignThroughDaemon = server.AlignMCPThroughDaemon
	config.SetSecretBackend(&server.RelayBackend{})
	t.Cleanup(func() {
		networkhttp.SecretRelay = nil
		mcp.AlignThroughDaemon = nil
		server.SetDaemonForTest("")
		config.SetSecretBackend(nil)
	})

	// The move goes through the daemon, then the header through the relay.
	if got := strings.Join(connectedMCP(t), ","); got != "web" {
		t.Fatalf("connected = %q", got)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "real") || strings.Contains(string(data), "stdio-value") {
		t.Fatalf("mcp.json keeps secrets: %s", data)
	}

	// A stdio server gets its own values and nothing else.
	values, err := server.MCPStdioSecretsThroughDaemon(t.Context(), path, "local")
	if err != nil || len(values) != 1 || values["mcp.local.K"] != "stdio-value" {
		t.Fatalf("stdio values = %v, %v", values, err)
	}
	for _, name := range []string{"web", "unknown"} {
		if values, err := server.MCPStdioSecretsThroughDaemon(t.Context(), path, name); err == nil {
			t.Fatalf("%s values = %v", name, values)
		}
	}

	// The relay sends an MCP secret only to the servers that use it.
	foreign := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("secret sent to a foreign host") }))
	defer foreign.Close()
	for _, target := range []struct{ url, key string }{{foreign.URL, "mcp.web.Authorization"}, {upstream.URL, "mcp.local.K"}} {
		request, _ := http.NewRequest(http.MethodGet, target.url, nil)
		request.Header.Set("Authorization", vault.Placeholder(target.key, ""))
		if response, err := networkhttp.DefaultClient.Do(request); err == nil {
			response.Body.Close()
			t.Fatalf("%s sent to %s", target.key, target.url)
		}
	}
	if keys, err := mcp.StdioSecretKeys(nil, path, "local"); err != nil || len(keys) != 1 {
		t.Fatalf("keys = %v, %v", keys, err)
	}

	// A key in use cannot be deleted from the vault side.
	remove := func(key string) int {
		request, _ := http.NewRequest(http.MethodDelete, daemon.URL+"/__solomon/vault/keys?key="+key, nil)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response.StatusCode
	}
	if code := remove("mcp.local.K"); code != http.StatusBadRequest {
		t.Fatalf("deleting a key in use = %d", code)
	}
	// Removing the server removes its key, visible in the next status.
	if err := os.WriteFile(path, []byte(`{"mcpServers":{"web":{"url":"`+upstream.URL+`","headers":{"Authorization":"${vault:mcp.web.Authorization}"}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	response, err := http.Get(daemon.URL + "/__solomon/vault")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if strings.Contains(string(body), "mcp.local.K") || !strings.Contains(string(body), "mcp.web.Authorization") {
		t.Fatalf("status = %s", body)
	}
}
