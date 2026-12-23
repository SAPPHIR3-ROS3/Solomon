//go:build windows || linux || darwin

package test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestVaultAPIServesTheCurrentUserOnly(t *testing.T) {
	service := vaultsvc.NewService()
	client := vaultClient(service, vaultsvc.Caller{User: "me", Dir: t.TempDir()})
	if err := client.Set(t.Context(), "openai.api_key", "sk-x"); err != nil {
		t.Fatal(err)
	}
	daemon := httptest.NewServer(server.VaultHandlerForTest(client))
	defer daemon.Close()

	response, err := http.Get(daemon.URL + "/__solomon/vault")
	if err != nil {
		t.Fatal(err)
	}
	var status server.VaultStatus
	_ = json.NewDecoder(response.Body).Decode(&status)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || !status.Available || !slices.Equal(status.Keys, []string{"openai.api_key"}) {
		t.Fatalf("status = %d %+v", response.StatusCode, status)
	}

	request, _ := http.NewRequest(http.MethodPost, daemon.URL+"/__solomon/vault/export", bytes.NewReader([]byte(`{"master":"","backup":"x"}`)))
	request.Header.Set("Origin", "https://evil.example")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign origin = %d", response.StatusCode)
	}

	response, err = http.Post(daemon.URL+"/__solomon/vault/export", "application/json", bytes.NewReader([]byte(`{"master":"","backup":"x"}`)))
	if err != nil {
		t.Fatal(err)
	}
	var failure struct{ Error string }
	_ = json.NewDecoder(response.Body).Decode(&failure)
	response.Body.Close()
	if response.StatusCode != http.StatusBadRequest || failure.Error == "" {
		t.Fatalf("export without master password = %d %q", response.StatusCode, failure.Error)
	}
}
