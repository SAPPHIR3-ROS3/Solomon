package test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelsdev"
	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func imageTestClient(baseURL string) openai.Client {
	return openai.NewClient(option.WithBaseURL(baseURL), option.WithAPIKey("test"), option.WithMaxRetries(0))
}

func TestIsImageModelIDRecognizesImageModels(t *testing.T) {
	for id, want := range map[string]bool{
		"gpt-image-2":                   true,
		"dall-e-3":                      true,
		"google/gemini-2.5-flash-image": true,
		"gpt-5.4":                       false,
		"claude-opus-5-5":               false,
	} {
		if got := imagegen.IsImageModelID(id); got != want {
			t.Errorf("IsImageModelID(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestOutputModalitiesAddsImageForImageModelsWithoutCatalog(t *testing.T) {
	if got := imagegen.OutputModalities(nil, "gpt-image-2", modelsdev.Model{}, false); len(got) != 1 || got[0] != "image" {
		t.Fatalf("expected image output, got %v", got)
	}
	var model modelsdev.Model
	model.Modalities.Output = []string{"text"}
	if got := imagegen.OutputModalities(nil, "gpt-5.4", model, true); len(got) != 1 || got[0] != "text" {
		t.Fatalf("expected catalog output, got %v", got)
	}
}

func TestSaveWritesUniqueTimestampedImages(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "images")
	data := testPNG(t)
	now := time.Date(2026, 12, 17, 10, 30, 0, 0, time.UTC)
	first, err := imagegen.Save(dir, "A red fox, at dawn!", data, now)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(first) != "20261217-103000-a-red-fox-at-dawn.png" {
		t.Fatalf("unexpected name %s", first)
	}
	second, err := imagegen.Save(dir, "A red fox, at dawn!", data, now)
	if err != nil || filepath.Base(second) != "20261217-103000-a-red-fox-at-dawn-2.png" {
		t.Fatalf("expected a new unique name, got %s %v", second, err)
	}
	if err := imagegen.WriteNew(first, data); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected WriteNew to refuse overwriting, got %v", err)
	}
}

func TestImagesAPIGeneratesWithoutReferences(t *testing.T) {
	data := testPNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images/generations" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["model"] != "gpt-image-2" || body["prompt"] != "a fox" || body["size"] != "1536x864" || body["quality"] != "high" || body["n"] != float64(1) {
			t.Errorf("unexpected body %v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(data)}}})
	}))
	defer srv.Close()
	gen, err := imagegen.NewGenerator(&config.Provider{Name: "OpenAI", BaseURL: srv.URL}, imageTestClient(srv.URL), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	out, err := gen.Generate(context.Background(), imagegen.Request{Model: "gpt-image-2", Prompt: "a fox", Aspect: imagegen.Aspect{W: 16, H: 9}, Quality: "high"})
	if err != nil || !bytes.Equal(out.Data, data) {
		t.Fatalf("unexpected result %d bytes, err %v", len(out.Data), err)
	}
}

func TestChatGPTSubUsesCodexImageRoutesAndReportsServedModel(t *testing.T) {
	data := testPNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/backend-api/codex/images/edits" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			t.Errorf("unexpected request %s %s", r.URL.Path, r.Header.Get("Content-Type"))
		}
		var body struct {
			Model  *string `json:"model"`
			Images []struct {
				ImageURL string `json:"image_url"`
			} `json:"images"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Model != nil {
			t.Errorf("auto model must not be sent, got %q", *body.Model)
		}
		if len(body.Images) != 1 || !strings.HasPrefix(body.Images[0].ImageURL, "data:image/png;base64,") {
			t.Errorf("unexpected images %v", body.Images)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "gpt-image-2-codex", "data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(data)}}})
	}))
	defer srv.Close()
	base := srv.URL + "/backend-api/codex/v1/"
	p := &config.Provider{Name: config.ProviderNameChatGPTSub, BaseURL: base, AuthKind: config.AuthKindOAuthChatGPT}
	gen, err := imagegen.NewGenerator(p, imageTestClient(base), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	ref := imagegen.Reference{Data: data, MIME: "image/png", Name: "ref.png"}
	out, err := gen.Generate(context.Background(), imagegen.Request{Model: imagegen.AutoModel, Prompt: "make it blue", References: []imagegen.Reference{ref}})
	if err != nil || out.Model != "gpt-image-2-codex" || !bytes.Equal(out.Data, data) {
		t.Fatalf("unexpected result model %q, err %v", out.Model, err)
	}
	if !imagegen.IsImageModel(context.Background(), p, imagegen.AutoModel) || imagegen.IsImageModel(context.Background(), &config.Provider{Name: "OpenRouter"}, imagegen.AutoModel) {
		t.Fatal("auto must be an image model only for ChatGPT Sub")
	}
}

func TestOpenAIEditsSendMultipartImages(t *testing.T) {
	data := testPNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images/edits" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("expected multipart body: %v", err)
		} else if r.FormValue("prompt") != "make it blue" || len(r.MultipartForm.File) == 0 {
			t.Errorf("unexpected form %v", r.MultipartForm.Value)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(data)}}})
	}))
	defer srv.Close()
	gen, err := imagegen.NewGenerator(&config.Provider{Name: "OpenAI", BaseURL: srv.URL}, imageTestClient(srv.URL), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	ref := imagegen.Reference{Data: data, MIME: "image/png", Name: "ref.png"}
	if _, err := gen.Generate(context.Background(), imagegen.Request{Model: "gpt-image-2", Prompt: "make it blue", References: []imagegen.Reference{ref}}); err != nil {
		t.Fatal(err)
	}
}

func TestOpenRouterGeneratesThroughImageRoute(t *testing.T) {
	data := testPNG(t)
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(data), "media_type": "image/png"}}})
	}))
	defer srv.Close()
	gen, err := imagegen.NewGenerator(&config.Provider{Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1"}, imageTestClient(srv.URL), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	ref := imagegen.Reference{Data: data, MIME: "image/png", Name: "ref.png"}
	out, err := gen.Generate(context.Background(), imagegen.Request{Model: "black-forest-labs/flux-3-image", Prompt: "a fox", Aspect: imagegen.Aspect{W: 9, H: 21}, Quality: "high", References: []imagegen.Reference{ref}})
	if err != nil || !bytes.Equal(out.Data, data) || out.Model != "black-forest-labs/flux-3-image" {
		t.Fatalf("unexpected result %+v, err %v", out.Model, err)
	}
	references, _ := body["input_references"].([]any)
	if body["aspect_ratio"] != "9:21" || body["quality"] != "high" || len(references) != 1 {
		t.Fatalf("unexpected body %v", body)
	}
}

func TestOpenRouterRoutersGenerateThroughChatCompletions(t *testing.T) {
	data := testPNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/chat/completions" || !strings.Contains(string(raw), `"modalities":["image","text"]`) || !strings.Contains(string(raw), `"image_config":{"aspect_ratio":"9:16"}`) {
			t.Errorf("unexpected request %s %s", r.URL.Path, raw)
		}
		w.Header().Set("Content-Type", "application/json")
		url := "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"","images":[{"type":"image_url","image_url":{"url":"`+url+`"}}]}}]}`)
	}))
	defer srv.Close()
	p := &config.Provider{Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1"}
	gen, err := imagegen.NewGenerator(p, imageTestClient(srv.URL), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	out, err := gen.Generate(context.Background(), imagegen.Request{Model: "openrouter/auto", Prompt: "a fox", Aspect: imagegen.Aspect{W: 9, H: 21}})
	if err != nil || !bytes.Equal(out.Data, data) {
		t.Fatalf("unexpected result %d bytes, err %v", len(out.Data), err)
	}
}

func TestImageGenerationRejectsTextOnlyProviders(t *testing.T) {
	p := &config.Provider{Name: config.ProviderNameClaudeSub, AuthKind: config.AuthKindOAuthClaude}
	if _, err := imagegen.NewGenerator(p, openai.Client{}, nil); err == nil {
		t.Fatal("expected Claude Sub to be unsupported")
	}
}
