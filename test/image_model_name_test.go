package test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	cursorauth "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/openai/codex"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestAutoImageModelNameFollowsReportedModel(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	if got := imagegen.ModelName(imagegen.AutoModel); got != "GPT Image" {
		t.Fatalf("default name = %q", got)
	}
	for _, tc := range []struct{ reported, want string }{
		{"gpt-image-2-codex", "GPT Image 2"},
		{"auto", "GPT Image 2"},
		{"../gpt-image-9", "GPT Image 2"},
		{"gpt-image-1.5", "GPT Image 1.5"},
		{"gpt-image-1-mini", "GPT Image 1 Mini"},
		{"GPT-Image-3-2027-01-31", "GPT Image 3"},
		{"chatgpt-image-latest", "GPT Image Latest"},
	} {
		if err := imagegen.RememberModel(imagegen.AutoModel, tc.reported); err != nil {
			t.Fatal(err)
		}
		if got := imagegen.ModelName(imagegen.AutoModel); got != tc.want {
			t.Fatalf("after %q: name = %q, want %q", tc.reported, got, tc.want)
		}
	}
}

func TestCursorImageNameFollowsProvenance(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	png := string(testPNG(t))
	for _, tc := range []struct{ image, agent, want string }{
		{png, "", "Grok Imagine"},
		{png + "\x6dsoftwareAgent\x6bNano Banana", "Nano Banana", "Nano Banana"},
		{png + "\x6dsoftwareAgent\x64a\x00/b", "a\x00/b", "Nano Banana"},
		{png + "\x6dsoftwareAgent\x6cGrok", "", "Nano Banana"},
		{png + "\x6dsoftwareAgent", "", "Nano Banana"},
		{png + "\x6dsoftwareAgent\xa2\x64name\x78\x19Grok Imagine Professional\x67version\x612", "Grok Imagine Professional", "Grok Imagine Professional"},
	} {
		agent := imagegen.SoftwareAgent([]byte(tc.image))
		if agent != tc.agent {
			t.Fatalf("agent = %q, want %q", agent, tc.agent)
		}
		if err := imagegen.RememberModel(imagegen.CursorModel, agent); err != nil {
			t.Fatal(err)
		}
		if got := imagegen.ModelName(imagegen.CursorModel); got != tc.want {
			t.Fatalf("after %q: name = %q, want %q", tc.agent, got, tc.want)
		}
	}
	if got := imagegen.ModelName(imagegen.AutoModel); got != "GPT Image" {
		t.Fatalf("the Cursor name must not change the GPT one, got %q", got)
	}
	if got := imagegen.ModelName("dall-e-3"); got != "" {
		t.Fatalf("named models keep their id, got %q", got)
	}
}

func TestGeneratedImageNamesAutoModelInCatalog(t *testing.T) {
	data := testPNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/latest":
			_, _ = w.Write([]byte(`{"version":"0.999.0"}`))
		case strings.HasSuffix(r.URL.Path, "/models"):
			_, _ = w.Write([]byte(`{"models":[{"slug":"gpt-5.5","visibility":"list","priority":1}]}`))
		case strings.HasSuffix(r.URL.Path, "/images/generations"):
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if _, sent := body["model"]; sent {
				t.Errorf("auto model must not be sent, got %v", body["model"])
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"model": "gpt-image-2-codex", "data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(data)}}})
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	base, registry := codex.ChatGPTSubAPIBase, codex.CodexVersionRegistryURL
	codex.ChatGPTSubAPIBase, codex.CodexVersionRegistryURL = srv.URL+"/backend-api/codex", srv.URL+"/latest"
	defer func() { codex.ChatGPTSubAPIBase, codex.CodexVersionRegistryURL = base, registry }()

	state, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	provider := config.ProviderNameChatGPTSub
	root := config.EmptyRoot()
	root.Providers = map[string]*config.Provider{provider: {
		Name: provider, BaseURL: srv.URL + "/backend-api/codex/v1/", AuthKind: config.AuthKindOAuthChatGPT,
		OAuthAccessToken: "token", OAuthRefreshToken: "refresh", OAuthAccountID: "acct", OAuthExpiresAt: "2099-01-01T00:00:00Z",
	}}
	root.Current = config.Current{Provider: provider, Model: "gpt-5.5"}
	root.ImageModel = config.Current{Provider: provider, Model: imagegen.AutoModel}
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}

	if got := catalogImageName(t, state.URL, imagegen.AutoModel, "?refresh=1"); got != "GPT Image" {
		t.Fatalf("name before any image = %q", got)
	}

	env := &tools.Env{Cfg: root, ProjRoot: t.TempDir(), ProjHex: widgetTestProject, ChatID: "chat-1", AllowDeferredTools: true, ParentToolName: "orchestrate"}
	result, err := runImageTool(t, env, "generateImage", map[string]any{"prompt": "A fox", "intent": "draw"})
	if err != nil {
		t.Fatal(err)
	}
	if result["model"] != "gpt-image-2-codex" {
		t.Fatalf("reported model = %v", result["model"])
	}
	if got := catalogImageName(t, state.URL, imagegen.AutoModel, ""); got != "GPT Image 2" {
		t.Fatalf("name after an image = %q", got)
	}
}

func TestCursorCatalogNamesImageModel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"0.999.0","models":[{"name":"composer-2.5","supportsAgent":true}]}`))
	}))
	defer srv.Close()
	registry := codex.CodexVersionRegistryURL
	codex.CodexVersionRegistryURL = srv.URL
	defer func() { codex.CodexVersionRegistryURL = registry }()
	defer cursorauth.SetModelsEndpointForTest(srv.URL)()

	state, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	provider := config.ProviderNameCursorSub
	root := config.EmptyRoot()
	root.Providers = map[string]*config.Provider{provider: {
		Name: provider, AuthKind: config.AuthKindOAuthCursor,
		OAuthAccessToken: "access", OAuthRefreshToken: "refresh", OAuthExpiresAt: "2099-01-01T00:00:00Z",
	}}
	root.Current = config.Current{Provider: provider, Model: "composer-2.5"}
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	if got := catalogImageName(t, state.URL, imagegen.CursorModel, "?refresh=1"); got != "Grok Imagine" {
		t.Fatalf("name = %q", got)
	}
}

func catalogImageName(t *testing.T, serverURL, model, query string) string {
	t.Helper()
	response, err := http.Get(serverURL + "/__solomon/models" + query)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var catalog struct {
		Providers []struct {
			Metadata map[string]struct {
				Name string `json:"name"`
			} `json:"metadata"`
		} `json:"providers"`
	}
	if err := json.NewDecoder(response.Body).Decode(&catalog); err != nil {
		t.Fatal(err)
	}
	if len(catalog.Providers) != 1 {
		t.Fatalf("unexpected catalog (%s): %+v", response.Status, catalog)
	}
	return catalog.Providers[0].Metadata[model].Name
}
