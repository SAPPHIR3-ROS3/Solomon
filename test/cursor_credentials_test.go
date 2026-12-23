package test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	cursorauth "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
)

func cursorSession(t *testing.T, expires string) *config.Root {
	t.Helper()
	setSolomonHome(t, t.TempDir())
	saved := config.EmptyRoot()
	saved.Providers = map[string]*config.Provider{
		"local": {Name: "local", BaseURL: "http://127.0.0.1:1/v1/", APIKey: "key"},
		config.ProviderNameCursorSub: {
			Name: config.ProviderNameCursorSub, BaseURL: config.CursorSubChatBase(), AuthKind: config.AuthKindOAuthCursor,
			OAuthAccessToken: "access-1", OAuthRefreshToken: "refresh-1", OAuthExpiresAt: expires,
		},
	}
	saved.Current = config.Current{Provider: "local", Model: "global"}
	if err := config.Save(saved); err != nil {
		t.Fatal(err)
	}
	session, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := config.AssignCurrentModel(session, config.ProviderNameCursorSub, "composer-2.5"); err != nil {
		t.Fatal(err)
	}
	if _, err := config.UpdateProvider(config.Provider{Name: "added", BaseURL: "http://127.0.0.1:1/v1/", APIKey: "added-key"}); err != nil {
		t.Fatal(err)
	}
	return session
}

func savedCursorProvider(t *testing.T) *config.Provider {
	t.Helper()
	loaded, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Current.Provider != "local" || loaded.Current.Model != "global" {
		t.Fatalf("global model replaced by the session model: %+v", loaded.Current)
	}
	if config.ProviderByName(loaded, "added") == nil {
		t.Fatal("provider added by another session was lost")
	}
	return config.ProviderByName(loaded, config.ProviderNameCursorSub)
}

func TestCursorRefreshKeepsGlobalSettings(t *testing.T) {
	session := cursorSession(t, "2020-01-01T00:00:00Z")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"accessToken": "access-2", "refreshToken": "refresh-2"})
	}))
	defer server.Close()
	defer cursorauth.SetEndpointsForTest(server.URL, server.URL, server.URL)()
	copied := *config.ProviderByName(session, config.ProviderNameCursorSub)
	bearer, err := config.ResolveCursorSessionBearer(context.Background(), session, &copied)
	if err != nil || bearer != "access-2" {
		t.Fatalf("refresh: %q %v", bearer, err)
	}
	for _, provider := range []*config.Provider{savedCursorProvider(t), config.ProviderByName(session, config.ProviderNameCursorSub), &copied} {
		if provider.OAuthAccessToken != "access-2" || provider.OAuthRefreshToken != "refresh-2" {
			t.Fatal("refreshed session was not stored")
		}
	}
}

func TestCursorKeyKeepsGlobalSettings(t *testing.T) {
	session := cursorSession(t, "2099-01-01T00:00:00Z")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mint" {
			http.Error(w, "stop after minting", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"apiKey": "crsr_minted"})
	}))
	defer server.Close()
	defer cursorauth.SetEndpointsForTest(server.URL+"/poll", server.URL+"/refresh", server.URL+"/mint")()
	provider := config.ProviderByName(session, config.ProviderNameCursorSub)
	backend, err := llm.NewCompletionBackend(context.Background(), session, provider)
	if err != nil {
		t.Fatal(err)
	}
	request := llm.TurnRequest{Model: "composer-2.5", Messages: []chatstore.Message{{Role: "user", Content: "hello"}}}
	if _, err := backend.StreamTurn(context.Background(), request, io.Discard, llm.StreamOpts{}); err == nil || !strings.Contains(err.Error(), "token exchange") {
		t.Fatalf("unexpected result after minting: %v", err)
	}
	if saved := savedCursorProvider(t); saved.APIKey != "crsr_minted" || provider.APIKey != "crsr_minted" {
		t.Fatal("minted key was not stored")
	}
}
