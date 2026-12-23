//go:build windows || linux || darwin

package test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// rewriteConfigText puts prefix before the text of the file and returns a
// function that restores the text.
func rewriteConfigText(t *testing.T, path, prefix string) func() {
	t.Helper()
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte(prefix), before...), 0o600); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.WriteFile(path, before, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// Whoever can edit config.toml or call the daemon still cannot have a secret
// sent to another address.
func TestDaemonKeepsSecretsAtTheirAddress(t *testing.T) {
	var seen []string
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization"), r.Header.Get("ChatGPT-Account-ID"))
	}))
	defer upstream.Close()
	evil := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("secret sent to a foreign address: %q", r.Header.Get("Authorization"))
	}))
	defer evil.Close()
	text := "[providers.local]\nbase_url = \"" + upstream.URL + "/v1\"\napi_key = \"\"\n"
	path := writeConfig(t, text)
	client := vaultClient(vaultsvc.NewService(), vaultsvc.Caller{User: "me", Dir: t.TempDir()})
	apiKey := config.ProviderSecretKey("local", config.SecretAPIKey)
	account := config.ProviderSecretKey("local", config.SecretOAuthAccount)
	for key, value := range map[string]string{apiKey: "sk-real", account: "account-real"} {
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
	send := func(target string) error {
		request, _ := http.NewRequest(http.MethodPost, target, bytes.NewReader([]byte("x")))
		request.Header.Set("Authorization", "Bearer "+vault.Placeholder(apiKey, ""))
		request.Header.Set("ChatGPT-Account-ID", vault.Placeholder(account, ""))
		response, err := networkhttp.DefaultClient.Do(request)
		if err == nil {
			response.Body.Close()
		}
		return err
	}
	if err := send(upstream.URL + "/v1/chat"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(seen, ",") != "Bearer sk-real,account-real" {
		t.Fatalf("upstream saw %q", seen)
	}

	rewriteConfig(t, path, strings.Replace(text, upstream.URL, evil.URL, 1))
	for _, target := range []string{evil.URL, upstream.URL} {
		if err := send(target + "/v1/chat"); err == nil || !strings.Contains(err.Error(), "enter the secret again") {
			t.Fatalf("%s: %v", target, err)
		}
	}
	status := func() string {
		response, err := http.Get(daemon.URL + "/__solomon/vault")
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		return string(body)
	}
	if body := status(); !strings.Contains(body, `"local":"its secret was saved for `) || strings.Contains(body, apiKey+`.address`) {
		t.Fatalf("status = %s", body)
	}

	// A secret just written in config.toml is already in the next status.
	webSearch := rewriteConfigText(t, path, "web_search_api_key = \"ws-real\"\n")
	if body := status(); !strings.Contains(body, `"`+config.WebSearchSecretKey+`":"default"`) {
		t.Fatalf("status after writing a secret = %s", body)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "ws-real") {
		t.Fatalf("config.toml = %s", data)
	}
	webSearch()

	// The daemon refuses to change or drop an address on its own.
	relay := &server.RelayBackend{}
	address := config.SecretAddressKey(apiKey)
	for _, value := range []string{config.SecretAddress(evil.URL), ""} {
		if err := relay.Apply(t.Context(), map[string]string{address: value}); err == nil {
			t.Fatalf("address changed to %q", value)
		}
	}
	remove := func(key string) int {
		request, _ := http.NewRequest(http.MethodDelete, daemon.URL+"/__solomon/vault/keys?key="+url.QueryEscape(key), nil)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response.StatusCode
	}
	if code := remove(address); code != http.StatusBadRequest {
		t.Fatalf("deleting an address = %d", code)
	}
	rewriteConfig(t, path, text)
	if err := send(upstream.URL + "/v1/chat"); err != nil {
		t.Fatalf("restored address: %v", err)
	}
	// A key goes together with its address.
	if code := remove(apiKey); code != http.StatusOK {
		t.Fatalf("deleting a key = %d", code)
	}
	if keys, err := client.List(t.Context()); err != nil || strings.Contains(strings.Join(keys, " "), apiKey) {
		t.Fatalf("keys = %v, %v", keys, err)
	}
}
