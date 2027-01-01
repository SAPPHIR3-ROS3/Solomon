package test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/openai/openai-go/v3/option"
	"solomon/internal/config"
	"solomon/internal/imagegen"
	"solomon/internal/llm"
	"solomon/internal/videogen"
)

func TestProviderErrorsKeepTheProviderExplanation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"type":"invalid_request_error","message":"context too long for lab-model"}}`)
	}))
	defer server.Close()
	client := llm.NewProviderClient(server.Client(), option.WithBaseURL(server.URL), option.WithAPIKey("k"))
	backend := &llm.OpenAIBackend{Client: client}
	images, err := imagegen.NewGenerator(&config.Provider{Name: "Lab", BaseURL: server.URL}, client, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	videos, err := videogen.NewGenerator(&config.Provider{Name: "Lab", BaseURL: server.URL}, client)
	if err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"turn": func() error {
			_, err := backend.StreamTurn(t.Context(), faultTurn(), io.Discard, llm.StreamOpts{})
			return err
		},
		"text": func() error {
			_, err := backend.CompleteText(t.Context(), llm.SimpleCompletionRequest{Model: "m", User: "hi"})
			return err
		},
		"image": func() error {
			_, err := images.Generate(t.Context(), imagegen.Request{Model: "m", Prompt: "a fox"})
			return err
		},
		"image edit": func() error {
			_, err := images.Generate(t.Context(), imagegen.Request{Model: "m", Prompt: "a fox", References: []imagegen.Reference{{Data: testPNG(t), MIME: "image/png", Name: "fox.png"}}})
			return err
		},
		"video": func() error {
			_, err := videos.Generate(t.Context(), videogen.Request{Model: "m", Prompt: "a fox"})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := call()
			if err == nil {
				t.Fatal("expected an error")
			}
			shown := llm.UserFacingAPIError(err)
			for _, want := range []string{"summary: invalid request", "HTTP: 400", "message: context too long for lab-model"} {
				if !strings.Contains(shown, want) {
					t.Errorf("%q is missing from %q", want, shown)
				}
			}
		})
	}
}

func TestProviderClientIgnoresOpenAIHeadersAndAdminKey(t *testing.T) {
	t.Setenv("OPENAI_CUSTOM_HEADERS", "Authorization: Bearer leaked\nX-Private: leaked")
	t.Setenv("OPENAI_ADMIN_KEY", "leaked")
	t.Setenv("OPENAI_API_KEY", "leaked")
	t.Setenv("OPENAI_BASE_URL", "http://127.0.0.1:9")
	t.Setenv("OPENAI_ORG_ID", "org-1")
	var seen []http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Clone())
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer server.Close()
	for _, key := range []string{"provider-key", ""} {
		client := llm.NewProviderClient(server.Client(), option.WithBaseURL(server.URL), option.WithAPIKey(key))
		if text, err := (&llm.OpenAIBackend{Client: client}).CompleteText(t.Context(), llm.SimpleCompletionRequest{Model: "m", User: "hi"}); err != nil || text != "ok" {
			t.Fatalf("text=%q err=%v", text, err)
		}
		var raw map[string]any
		if err := client.Get(t.Context(), "anything", nil, &raw); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 4 {
		t.Fatalf("requests=%d", len(seen))
	}
	for i, header := range seen {
		for name, values := range header {
			if strings.Contains(strings.Join(values, " "), "leaked") {
				t.Errorf("request %d sends %s", i, name)
			}
		}
		if i < 2 && header.Get("Authorization") != "Bearer provider-key" {
			t.Errorf("request %d authorization=%q", i, header.Get("Authorization"))
		}
		if header.Get("OpenAI-Organization") != "org-1" {
			t.Errorf("request %d lost the organization", i)
		}
	}
}

func TestVideoFollowsLinksOfTheProvider(t *testing.T) {
	fastVideoPolls(t)
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("the key reached the storage")
		}
		_, _ = w.Write(testMP4())
	}))
	defer storage.Close()
	var polled, downloaded bool
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("%s has authorization %q", r.URL, r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.RequestURI() {
		case "/api/v1/videos":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "gen-1", "status": "pending", "polling_url": server.URL + "/jobs/a%2Fb?view=full"})
		case "/jobs/a%2Fb?view=full":
			polled = true
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "gen-1", "status": "completed", "unsigned_urls": []string{server.URL + "/files/gen-1?index=0"}})
		case "/files/gen-1?index=0":
			downloaded = true
			http.Redirect(w, r, strings.Replace(storage.URL, "127.0.0.1", "localhost", 1)+"/clip.mp4", http.StatusFound)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	base := server.URL + "/api/v1"
	generator, err := videogen.NewGenerator(&config.Provider{Name: "Lab", BaseURL: base}, llm.NewProviderClient(server.Client(), option.WithBaseURL(base), option.WithAPIKey("test-key")))
	if err != nil {
		t.Fatal(err)
	}
	video, err := generator.Generate(t.Context(), videogen.Request{Model: "m", Prompt: "a fox"})
	if err != nil || !bytes.Equal(video.Data, testMP4()) || !polled || !downloaded {
		t.Fatalf("polled=%v downloaded=%v err=%v", polled, downloaded, err)
	}
}
