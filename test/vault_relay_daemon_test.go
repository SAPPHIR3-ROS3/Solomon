//go:build windows || linux || darwin

package test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

func TestSecretRelayPutsSecretsInForTheirHostsOnly(t *testing.T) {
	var seen []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization"))
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Upstream", "yes")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write(append([]byte("echo:"), body...))
	}))
	defer upstream.Close()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("secret sent to a foreign host: %q", r.Header.Get("Authorization"))
	}))
	defer other.Close()

	writeConfig(t, "[providers.local]\nbase_url = \""+upstream.URL+"/v1\"\napi_key = \"\"\n")
	service := vaultsvc.NewService()
	client := vaultClient(service, vaultsvc.Caller{User: "me", Dir: t.TempDir()})
	apiKey := config.ProviderSecretKey("local", config.SecretAPIKey)
	refreshKey := config.ProviderSecretKey("local", config.SecretOAuthRefresh)
	for key, value := range map[string]string{apiKey: "sk-real", refreshKey: "refresh-real"} {
		if err := client.Set(t.Context(), key, value); err != nil {
			t.Fatal(err)
		}
	}
	daemon := httptest.NewServer(server.SecretsHandlerForTest(client))
	defer daemon.Close()
	server.SetDaemonForTest(daemon.URL)
	networkhttp.SecretRelay = server.RelaySecretRequest
	t.Cleanup(func() {
		networkhttp.SecretRelay = nil
		server.SetDaemonForTest("")
		config.SetSecretBackend(nil)
	})

	send := func(target, key string) (*http.Response, error) {
		request, _ := http.NewRequest(http.MethodPost, target, bytes.NewReader([]byte("hello")))
		request.Header.Set("Authorization", "Bearer "+vault.Placeholder(key, ""))
		return networkhttp.DefaultClient.Do(request)
	}
	response, err := send(upstream.URL+"/v1/chat", apiKey)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusCreated || response.Header.Get("X-Upstream") != "yes" || string(body) != "echo:hello" {
		t.Fatalf("relayed response = %d %v %q", response.StatusCode, response.Header, body)
	}
	if len(seen) != 1 || seen[0] != "Bearer sk-real" {
		t.Fatalf("upstream saw %q", seen)
	}

	if _, err := send(other.URL+"/steal", apiKey); err == nil || !strings.Contains(err.Error(), "may not be sent") {
		t.Fatalf("foreign host error = %v", err)
	}
	if _, err := send(upstream.URL+"/v1/chat", refreshKey); err == nil {
		t.Fatal("a refresh token was relayed")
	}

	// Browsers always send Origin; the secret routes refuse them.
	request, _ := http.NewRequest(http.MethodGet, daemon.URL+"/__solomon/vault/secrets", nil)
	request.Header.Set("Origin", daemon.URL)
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("browser request = %d", response.StatusCode)
	}
	// The relay is not an open proxy.
	request, _ = http.NewRequest(http.MethodPost, daemon.URL+"/__solomon/vault/relay", nil)
	request.Header.Set("X-Solomon-Relay-Method", "GET")
	request.Header.Set("X-Solomon-Relay-URL", upstream.URL)
	request.Header.Set("X-Solomon-Relay-Headers", "e30=")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("request without secret = %d", response.StatusCode)
	}

	// Other processes see placeholders and store secrets through the daemon.
	relay := &server.RelayBackend{}
	entries, err := relay.Entries(context.Background())
	if err != nil || !vault.IsPlaceholder(entries[apiKey]) || strings.Contains(entries[apiKey], "sk-real") {
		t.Fatalf("relay entries = %v, %v", entries, err)
	}
	if err := relay.Apply(context.Background(), map[string]string{config.WebSearchSecretKey: "ws"}); err != nil {
		t.Fatal(err)
	}
	if value, err := client.Get(t.Context(), config.WebSearchSecretKey); err != nil || value != "ws" {
		t.Fatalf("web search key = %q, %v", value, err)
	}
	if err := relay.Apply(context.Background(), map[string]string{"proxy_ca.key": "x"}); err == nil {
		t.Fatal("a key outside the secret namespaces was accepted")
	}
}

// Reaching the daemon reads settings; that read must not ask for secrets
// again (it deadlocked the CLI before).
func TestRelayBackendLoadDoesNotRecurse(t *testing.T) {
	writeConfig(t, "server_port = 1\n[providers.local]\nbase_url = \"https://example.invalid/v1\"\napi_key = \"\"\n")
	server.SetDaemonForTest("")
	config.SetSecretBackend(&server.RelayBackend{})
	t.Cleanup(func() { config.SetSecretBackend(nil) })
	done := make(chan error, 1)
	go func() {
		_, err := config.Load()
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("config.Load with the relay backend did not return")
	}
}
