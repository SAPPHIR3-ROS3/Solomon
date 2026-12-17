package test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
)

func TestParseAspectAcceptsOnlyListedRatios(t *testing.T) {
	for _, raw := range imagegen.AspectRatios {
		if _, err := imagegen.ParseAspect(raw); err != nil {
			t.Errorf("ParseAspect(%q): %v", raw, err)
		}
	}
	if aspect, err := imagegen.ParseAspect(" auto "); err != nil || !aspect.IsZero() {
		t.Fatalf("auto should mean no preference, got %v %v", aspect, err)
	}
	for _, raw := range []string{"7:3", "16x9", "3:1", "abc"} {
		if _, err := imagegen.ParseAspect(raw); err == nil || !strings.Contains(err.Error(), "16:9") {
			t.Errorf("ParseAspect(%q) should fail listing the accepted ratios, got %v", raw, err)
		}
	}
}

func TestAspectNearestUsesClosestRatio(t *testing.T) {
	for _, tc := range []struct {
		aspect  imagegen.Aspect
		options []string
		want    string
	}{
		{imagegen.Aspect{W: 21, H: 9}, []string{"1:1", "4:3", "16:9"}, "16:9"},
		{imagegen.Aspect{W: 9, H: 21}, []string{"1:1", "9:16", "3:4"}, "9:16"},
		{imagegen.Aspect{W: 5, H: 4}, []string{"1024x1024", "1536x1024", "1024x1536"}, "1536x1024"},
		{imagegen.Aspect{W: 1, H: 1}, []string{"1536x1024", "1024x1024", "1024x1536"}, "1024x1024"},
		{imagegen.Aspect{W: 5, H: 4}, []string{"25:16", "1:1"}, "1:1"},
		{imagegen.Aspect{W: 4, H: 5}, []string{"16:25", "1:1"}, "1:1"},
		{imagegen.Aspect{W: 2, H: 1}, []string{"4:1", "1:1"}, "4:1"},
		{imagegen.Aspect{W: 3, H: 2}, []string{"9:4", "1:1"}, "9:4"},
		{imagegen.Aspect{W: 1, H: 1}, []string{"4:3", "3:4"}, "4:3"},
		{imagegen.Aspect{W: 16, H: 9}, []string{"1024x1024", "1536x1024", "1024x1536"}, "1536x1024"},
	} {
		if got := tc.aspect.Nearest(tc.options); got != tc.want {
			t.Errorf("%s nearest in %v = %s, want %s", tc.aspect, tc.options, got, tc.want)
		}
	}
}

func imageRequestBody(t *testing.T, p *config.Provider, base, model string, aspect imagegen.Aspect) map[string]any {
	t.Helper()
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(testPNG(t))}}})
	}))
	defer srv.Close()
	p.BaseURL = srv.URL + base
	gen, err := imagegen.NewGenerator(p, imageTestClient(p.BaseURL), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gen.Generate(context.Background(), imagegen.Request{Model: model, Prompt: "a fox", Aspect: aspect}); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestImagesAPIAspectAdapters(t *testing.T) {
	for _, tc := range []struct {
		model  string
		aspect imagegen.Aspect
		size   string
	}{
		{"gpt-image-2", imagegen.Aspect{W: 21, H: 9}, "1536x656"},
		{"gpt-image-2.6", imagegen.Aspect{W: 4, H: 5}, "1232x1536"},
		{"gpt-image-2", imagegen.Aspect{W: 1, H: 1}, "1024x1024"},
		{"gpt-image-2", imagegen.Aspect{W: 1, H: 2}, "768x1536"},
		{"gpt-image-1", imagegen.Aspect{W: 16, H: 9}, "1536x1024"},
		{"dall-e-3", imagegen.Aspect{W: 9, H: 16}, "1024x1792"},
	} {
		body := imageRequestBody(t, &config.Provider{Name: "OpenAI"}, "", tc.model, tc.aspect)
		if body["size"] != tc.size || body["aspect_ratio"] != nil {
			t.Errorf("%s %s: body %v, want size %s", tc.model, tc.aspect, body, tc.size)
		}
	}
	body := imageRequestBody(t, &config.Provider{Name: "xAI"}, "", "grok-imagine-image", imagegen.Aspect{W: 3, H: 2})
	if body["aspect_ratio"] != "3:2" || body["size"] != nil {
		t.Fatalf("compatible server should get aspect_ratio, got %v", body)
	}
}

func TestChatGPTSubAppendsAspectToPrompt(t *testing.T) {
	p := &config.Provider{Name: config.ProviderNameChatGPTSub, AuthKind: config.AuthKindOAuthChatGPT}
	body := imageRequestBody(t, p, "/backend-api/codex/v1/", imagegen.AutoModel, imagegen.Aspect{W: 9, H: 16})
	prompt, _ := body["prompt"].(string)
	if !strings.HasSuffix(prompt, "Aspect ratio: 9:16 (portrait, taller than wide).") || body["size"] != nil || body["model"] != nil {
		t.Fatalf("unexpected body %v", body)
	}
}
