package test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

func imageToolEnv(t *testing.T, baseURL string, imageModel config.Current) *tools.Env {
	t.Helper()
	t.Setenv("SOLOMON_HOME", t.TempDir())
	root := config.EmptyRoot()
	root.Providers = map[string]*config.Provider{"Images": {Name: "Images", BaseURL: baseURL, APIKey: "test", APIProtocol: config.APIProtocolOpenAI}}
	root.Current = config.Current{Provider: "Images", Model: "gpt-5.4"}
	root.ImageModel = imageModel
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	return &tools.Env{Cfg: root, ProjRoot: t.TempDir(), ProjHex: widgetTestProject, ChatID: "chat-1", AllowDeferredTools: true, ParentToolName: "orchestrate"}
}

func runImageTool(t *testing.T, env *tools.Env, name string, args map[string]any) (map[string]any, error) {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	out, err := tools.Exec(t.Context(), env, "agent", tooling.Invocation{Name: name, Args: raw})
	if err != nil {
		return nil, err
	}
	result, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("unexpected result %T", out)
	}
	return result, nil
}

func TestGenerateImageToolSavesOneImageWithDefaultModel(t *testing.T) {
	data := testPNG(t)
	var gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, _ = body["model"].(string)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(data)}}})
	}))
	defer srv.Close()
	env := imageToolEnv(t, srv.URL, config.Current{Provider: "Images", Model: "gpt-image-2"})

	result, err := runImageTool(t, env, "generateImage", map[string]any{"prompt": "A fox", "intent": "draw"})
	if err != nil {
		t.Fatal(err)
	}
	if gotModel != "gpt-image-2" {
		t.Fatalf("model = %q", gotModel)
	}
	path, _ := result["path"].(string)
	if !strings.HasPrefix(path, widgets.MediaScheme) || !strings.HasSuffix(path, "-a-fox.png") {
		t.Fatalf("unexpected path %q", path)
	}
	saved, err := os.ReadFile(chatMediaTestPath(t, "chat-1", path))
	if err != nil || !bytes.Equal(saved, data) {
		t.Fatalf("saved image mismatch: %v", err)
	}
	if result["width"] != 2 || result["height"] != 2 {
		t.Fatalf("expected real dimensions, got %v x %v", result["width"], result["height"])
	}
	_, attachments := images.TakeToolAttachments(result)
	if len(attachments) != 1 || !attachments[0].Generated || !attachments[0].PresentationOnly {
		t.Fatalf("unexpected attachments %+v", attachments)
	}

	if _, err := runImageTool(t, env, "generateImage", map[string]any{"prompt": "A fox", "model": "dall-e-3", "intent": "draw"}); err != nil {
		t.Fatal(err)
	}
	if gotModel != "dall-e-3" {
		t.Fatalf("override model = %q", gotModel)
	}
	if entries, err := os.ReadDir(env.ProjRoot); err != nil || len(entries) != 0 {
		t.Fatalf("the project must stay untouched, got %v %v", entries, err)
	}
	if _, err := runImageTool(t, env, "generateImage", map[string]any{"prompt": "A fox", "outputPath": "art/fox.png", "intent": "draw"}); err == nil || !strings.Contains(err.Error(), "exportMedia") {
		t.Fatalf("expected a hint to exportMedia, got %v", err)
	}
}

func TestGenerateImageToolRequiresAModel(t *testing.T) {
	env := imageToolEnv(t, "http://127.0.0.1:1", config.Current{})
	_, err := runImageTool(t, env, "generateImage", map[string]any{"prompt": "A fox", "intent": "draw"})
	if err == nil || !strings.Contains(err.Error(), "listImageModels") {
		t.Fatalf("expected a hint to listImageModels, got %v", err)
	}
}

func TestListImageModelsToolFiltersImageModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "gpt-5.4"}, {"id": "gpt-image-2"}, {"id": "dall-e-3"}}})
	}))
	defer srv.Close()
	env := imageToolEnv(t, srv.URL, config.Current{Provider: "Images", Model: "gpt-image-2"})

	result, err := runImageTool(t, env, "listImageModels", map[string]any{"intent": "pick"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(result)
	var listed struct {
		Models []struct {
			Model   string `json:"model"`
			Default bool   `json:"default"`
		} `json:"models"`
	}
	if err := json.Unmarshal(raw, &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Models) != 2 || listed.Models[0].Model != "gpt-image-2" || !listed.Models[0].Default || listed.Models[1].Model != "dall-e-3" {
		t.Fatalf("unexpected models %s", raw)
	}
}

func TestGenerateImageToolFallsBackToFirstImageModelOfChatProvider(t *testing.T) {
	data := testPNG(t)
	var gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/models") {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "gpt-5.4"}, {"id": "dall-e-3"}, {"id": "gpt-image-2"}}})
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, _ = body["model"].(string)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(data)}}})
	}))
	defer srv.Close()
	env := imageToolEnv(t, srv.URL, config.Current{})

	result, err := runImageTool(t, env, "generateImage", map[string]any{"prompt": "A fox", "intent": "draw"})
	if err != nil {
		t.Fatal(err)
	}
	if gotModel != "dall-e-3" || result["provider"] != "Images" {
		t.Fatalf("expected the first image model of the chat provider, got %q %v", gotModel, result["provider"])
	}
}

func TestGenerateImageToolRejectsUnlistedAspectRatio(t *testing.T) {
	env := imageToolEnv(t, "http://127.0.0.1:1", config.Current{Provider: "Images", Model: "gpt-image-2"})
	_, err := runImageTool(t, env, "generateImage", map[string]any{"prompt": "A fox", "aspectRatio": "7:3", "intent": "draw"})
	if err == nil || !strings.Contains(err.Error(), "21:9") {
		t.Fatalf("expected the accepted ratios in the error, got %v", err)
	}
}
