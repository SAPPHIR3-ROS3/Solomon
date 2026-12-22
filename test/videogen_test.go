package test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelsapi"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelsdev"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/videogen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

func testMP4() []byte {
	return append([]byte("\x00\x00\x00\x18ftypisom\x00\x00\x02\x00isommp41"), bytes.Repeat([]byte("frame"), 40)...)
}

func fastVideoPolls(t *testing.T) {
	previous := videogen.PollInterval
	videogen.PollInterval = time.Millisecond
	t.Cleanup(func() { videogen.PollInterval = previous })
}

func TestVideoModelNames(t *testing.T) {
	for id, want := range map[string]bool{
		"sora-2": true, "google/veo-3.1": true, "Wan-AI/Wan2.2-T2V-A14B": true, "bytedance/seedance-2.5": true, "x-ai/grok-imagine-video": true,
		"gpt-5.4": false, "llava-next-video-7b": false, "video-llava": false, "grok-imagine-image": false, "wander-7b": false,
	} {
		if got := videogen.IsVideoModelID(id); got != want {
			t.Errorf("IsVideoModelID(%q) = %v", id, got)
		}
	}
	var text modelsdev.Model
	text.Modalities.Output = []string{"text"}
	if got := videogen.OutputModalities(nil, "sora-2", text, true); !slices.Equal(got, []string{"text"}) {
		t.Fatalf("a declared output must win over the name, got %v", got)
	}
}

func TestProviderListDeclaresModelOutputs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"data":[
			{"id":"lab/clip","architecture":{"output_modalities":["video"]},"endpoints":["/api/v1/videos"]},
			{"id":"lab/paint","output_modalities":["image"]},
			{"id":"lab/paint:batch","architecture":{"output_modalities":["image"]},"endpoints":["/api/v1/batches"]},
			{"id":"lab/odd","endpoints":{"chat":true}},
			{"id":"lab/plain"}]}`)
	}))
	defer srv.Close()
	ids, err := modelsapi.ListWithOpts(srv.URL, "", modelsapi.ListOpts{})
	if err != nil || !slices.Equal(ids, []string{"lab/clip", "lab/paint", "lab/odd", "lab/plain"}) {
		t.Fatalf("unexpected models %v %v", ids, err)
	}
	p := &config.Provider{Name: "Lab", BaseURL: srv.URL + "/"}
	for id, want := range map[string][]string{"lab/clip": {"video"}, "lab/paint": {"image"}, "lab/plain": nil} {
		if got := videogen.OutputModalities(p, id, modelsdev.Model{}, false); !slices.Equal(got, want) {
			t.Errorf("%s outputs %v, want %v", id, got, want)
		}
	}
}

func TestOpenAIVideoJob(t *testing.T) {
	fastVideoPolls(t)
	polls, downloads := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/videos":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Error(err)
				return
			}
			form := r.MultipartForm
			if form.Value["model"][0] != "wan2.2" || form.Value["prompt"][0] != "a fox" || form.Value["seconds"][0] != "4" || form.Value["size"][0] != "1080x1920" {
				t.Errorf("unexpected form %v", form.Value)
			}
			if files := form.File["input_reference"]; len(files) != 1 || files[0].Header.Get("Content-Type") != "image/png" {
				t.Errorf("unexpected files %v", form.File)
			}
			_, _ = io.WriteString(w, `{"id":"video_1","status":"queued"}`)
		case "GET /v1/videos/video_1":
			polls++
			switch polls {
			case 1:
				_, _ = io.WriteString(w, `{"id":"video_1","status":"processing"}`)
			case 2:
				w.WriteHeader(http.StatusBadGateway)
			default:
				_, _ = io.WriteString(w, `{"id":"video_1","status":"completed","model":"wan2.2-t2v","error":null}`)
			}
		case "GET /v1/videos/video_1/content":
			if downloads++; downloads == 1 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(testMP4())
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	generator, err := videogen.NewGenerator(&config.Provider{Name: "Local", BaseURL: srv.URL + "/v1/"}, imageTestClient(srv.URL+"/v1/"))
	if err != nil {
		t.Fatal(err)
	}
	frame := &imagegen.Reference{Data: testPNG(t), MIME: "image/png", Name: "fox.png"}
	request := videogen.Request{Model: "wan2.2", Prompt: "a fox", FirstFrame: frame, Aspect: imagegen.Aspect{W: 9, H: 16}, Resolution: "1080p", Seconds: 4}
	video, err := generator.Generate(context.Background(), request)
	if err != nil || !bytes.Equal(video.Data, testMP4()) || video.MIME != "video/mp4" || video.Model != "wan2.2-t2v" || video.JobID != "video_1" {
		t.Fatalf("unexpected video %+v %v", video, err)
	}
	request.LastFrame = frame
	if _, err := generator.Generate(context.Background(), request); err == nil || !strings.Contains(err.Error(), "single image") {
		t.Fatalf("expected the last frame to be refused, got %v", err)
	}
}

func TestVideoToolKeepsOpenRouterVideoInChat(t *testing.T) {
	fastVideoPolls(t)
	submissions, status := 0, "completed"
	var stolen bool
	evil := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { stolen = true }))
	defer evil.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/videos":
			submissions++
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "gen-1", "status": "pending", "polling_url": evil.URL + "/videos/gen-1"})
		case r.URL.Path == "/videos/gen-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "gen-1", "status": status, "error": "blocked by moderation", "unsigned_urls": []string{evil.URL + "/x"}, "usage": map[string]any{"cost": 0.25}})
		case r.URL.Path == "/videos/gen-1/content":
			_, _ = w.Write(testMP4())
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	env := imageToolEnv(t, srv.URL, config.Current{})

	if _, err := runImageTool(t, env, "generateVideo", map[string]any{"prompt": "A fox", "intent": "film"}); err == nil || !strings.Contains(err.Error(), "listVideoModels") || submissions != 0 {
		t.Fatalf("expected no video without a chosen model, got %v", err)
	}
	if _, err := config.UpdateVideoModel("Images", "lab/clip"); err != nil {
		t.Fatal(err)
	}
	result, err := runImageTool(t, env, "generateVideo", map[string]any{"prompt": "A fox", "intent": "film"})
	if err != nil {
		t.Fatal(err)
	}
	path, _ := result["path"].(string)
	if !strings.HasPrefix(path, widgets.MediaScheme) || !strings.HasSuffix(path, "-a-fox.mp4") || result["cost_usd"] != 0.25 {
		t.Fatalf("unexpected result %v", result)
	}
	if saved, err := os.ReadFile(chatMediaTestPath(t, "chat-1", path)); err != nil || !bytes.Equal(saved, testMP4()) {
		t.Fatalf("saved video mismatch: %v", err)
	}
	widget, err := runImageTool(t, env, "createWidget", map[string]any{"items": []string{path}, "intent": "show"})
	if err != nil || widget["type"] != widgets.TypeVideo {
		t.Fatalf("unexpected widget %v %v", widget, err)
	}
	if _, err := runImageTool(t, env, "generateVideo", map[string]any{"job": "gen-1", "intent": "collect"}); err != nil || submissions != 1 {
		t.Fatalf("collecting a job must not submit again: %d submissions, %v", submissions, err)
	}
	status = "failed"
	if _, err := runImageTool(t, env, "generateVideo", map[string]any{"job": "gen-1", "intent": "collect"}); err == nil || !strings.Contains(err.Error(), "blocked by moderation") {
		t.Fatalf("expected the provider's reason, got %v", err)
	}
	if stolen {
		t.Fatal("the API key must not reach other hosts")
	}
}

func TestOpenRouterVideoRequest(t *testing.T) {
	fastVideoPolls(t)
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	generator, err := videogen.NewGenerator(&config.Provider{Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1"}, imageTestClient(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	silent := false
	image := imagegen.Reference{Data: testPNG(t), MIME: "image/png", Name: "fox.png"}
	_, err = generator.Generate(context.Background(), videogen.Request{Model: "google/veo-3.1", Prompt: "a fox", LastFrame: &image, References: []imagegen.Reference{image}, Aspect: imagegen.Aspect{W: 16, H: 9}, Resolution: "720p", Seconds: 8, Audio: &silent})
	if err == nil {
		t.Fatal("expected the refusal to be reported")
	}
	frames, _ := body["frame_images"].([]any)
	references, _ := body["input_references"].([]any)
	if body["duration"] != 8.0 || body["aspect_ratio"] != "16:9" || body["resolution"] != "720p" || body["generate_audio"] != false || len(frames) != 1 || len(references) != 1 {
		t.Fatalf("unexpected body %v", body)
	}
	if frame := frames[0].(map[string]any); frame["frame_type"] != "last_frame" || frame["type"] != "image_url" {
		t.Fatalf("unexpected frame %v", frame)
	}
}

func TestVideoSpecs(t *testing.T) {
	specs, err := videogen.ParseSpecs(json.NewDecoder(strings.NewReader(`{"data":[
		{"id":"a","supported_durations":[8,4,6],"pricing_skus":{"per_second":"0.4"},"required_input_modalities":["text"]},
		{"id":"b","supported_durations":[-1,3,4,5,6,10],"required_input_modalities":["image","audio"]},
		{"id":"c","supported_durations":null},{"id":7}]}`)))
	if err != nil || len(specs) != 3 {
		t.Fatalf("unexpected specs %v %v", specs, err)
	}
	if specs["a"].Durations() != "4, 6, 8" || specs["b"].Durations() != "3-6, 10" || specs["c"].Durations() != "" {
		t.Fatalf("unexpected durations %q %q", specs["a"].Durations(), specs["b"].Durations())
	}
	if !specs["a"].Usable() || specs["b"].Usable() {
		t.Fatal("models that need audio or video input cannot be used")
	}
}
