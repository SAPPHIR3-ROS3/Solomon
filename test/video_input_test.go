package test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/clipboard"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/video"
	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/option"
)

func copyVideoFixture(t *testing.T, name, target string) []byte {
	t.Helper()
	data, err := os.ReadFile(videoFixture(name))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return data
}

func videoTurn(t *testing.T, model string) llm.TurnRequest {
	t.Helper()
	path := filepath.Join(t.TempDir(), "clip.mp4")
	copyVideoFixture(t, "h264.mp4", path)
	files := map[int]string{0: path}
	return llm.TurnRequest{
		Model:      model,
		ImageFiles: files,
		Messages:   []chatstore.Message{{Role: "user", Content: images.CanonicalizeUserLineForStorage("what happens in [img-0]?", files)}},
	}
}

func videoBackend(key string, bodies *[]string, refuseVideo bool) *llm.OpenAIBackend {
	client := openai.NewClient(option.WithAPIKey("test"), option.WithMaxRetries(0), option.WithMiddleware(func(r *http.Request, _ option.MiddlewareNext) (*http.Response, error) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		*bodies = append(*bodies, string(body))
		if refuseVideo && strings.Contains(string(body), "video_url") {
			return &http.Response{StatusCode: 400, Request: r, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"video is not supported"}}`))}, nil
		}
		return &http.Response{StatusCode: 200, Request: r, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(openaiResilienceOKSSE()))}, nil
	}))
	return &llm.OpenAIBackend{Client: client, VideoKey: key, VideoInput: func(context.Context, string) (llm.VideoInput, bool) {
		return llm.ProviderVideoInput("https://openrouter.ai/api/v1")
	}}
}

func TestVideoSentToModelThatAcceptsIt(t *testing.T) {
	var bodies []string
	req := videoTurn(t, "sees-video")
	if _, err := videoBackend(t.Name(), &bodies, false).StreamTurn(context.Background(), req, io.Discard, llm.StreamOpts{}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(req.ImageFiles[0])
	want := `"video_url":{"url":"data:video/mp4;base64,` + base64.StdEncoding.EncodeToString(data) + `"}`
	if len(bodies) != 1 || !strings.Contains(bodies[0], want) || !strings.Contains(bodies[0], `"type":"video_url"`) || strings.Contains(bodies[0], "image_url") {
		t.Fatalf("%d requests, video part missing", len(bodies))
	}
	if tokens := llm.CountTurnPrompt(req); tokens < 1000 || tokens > 20000 {
		t.Fatalf("estimated %d tokens", tokens)
	}
}

func TestRefusedVideoFallsBackToSheets(t *testing.T) {
	var bodies []string
	backend := videoBackend(t.Name(), &bodies, true)
	req := videoTurn(t, "refuses-video")
	for range 2 {
		if _, err := backend.StreamTurn(context.Background(), req, io.Discard, llm.StreamOpts{}); err != nil {
			t.Fatal(err)
		}
	}
	if len(bodies) != 3 || !strings.Contains(bodies[0], "video_url") {
		t.Fatalf("%d requests", len(bodies))
	}
	for _, body := range bodies[1:] {
		if strings.Contains(body, "video_url") || strings.Count(body, "data:image/jpeg;base64,") != 2 || !strings.Contains(body, "Scene changes at 0:03.0, 0:06.0") {
			t.Fatal("contact sheets missing from the fallback")
		}
	}
}

func TestVideoWithoutNativeSupportUsesSheets(t *testing.T) {
	if _, ok := llm.ProviderVideoInput("https://api.openai.com/v1"); ok {
		t.Fatal("OpenAI does not accept video")
	}
	var bodies []string
	backend := videoBackend(t.Name(), &bodies, false)
	backend.VideoInput = llm.CatalogVideoInput("openai", "https://api.openai.com/v1")
	if _, err := backend.StreamTurn(context.Background(), videoTurn(t, "no-video"), io.Discard, llm.StreamOpts{}); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 1 || strings.Count(bodies[0], "data:image/jpeg;base64,") != 2 {
		t.Fatal("contact sheets missing")
	}
}

func TestVideoAttachmentThroughServer(t *testing.T) {
	requests := make(chan string, 4)
	provider := newAnthropicMockServer(t, "/v1/messages", func(r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests <- string(body)
	}, anthropicSSEBody(
		map[string]any{"type": "message_start", "message": map[string]any{"usage": map[string]any{"input_tokens": 1}}},
		map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": "ok"}},
		map[string]any{"type": "message_delta", "usage": map[string]any{"output_tokens": 1}, "delta": map[string]any{"stop_reason": "end_turn"}},
	), 0)
	defer provider.Close()
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	config := fmt.Sprintf("[current]\nprovider = \"test\"\nmodel = \"claude-test\"\n[providers.test]\nbase_url = %q\napi_key = \"test-key\"\napi_protocol = \"anthropic\"\n", provider.URL)
	if err := os.WriteFile(filepath.Join(os.Getenv("SOLOMON_HOME"), "config.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	var project struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	decodeServerTestJSON(t, postJSONForServerTest(t, server.URL+"/__solomon/projects", map[string]string{"path": t.TempDir()}), &project)
	base := server.URL + "/__solomon/projects/" + project.Project.ID + "/chats"
	var chat struct {
		ID string `json:"id"`
	}
	decodeServerTestJSON(t, postJSONForServerTest(t, base, map[string]string{"title": "Video"}), &chat)
	send := func(name string) (int, string) {
		data, err := os.ReadFile(videoFixture(name))
		if err != nil {
			t.Fatal(err)
		}
		response := postJSONForServerTest(t, base+"/"+chat.ID+"/messages", map[string]any{
			"content": "Watch [img-0: clip.webm]",
			"images":  []map[string]string{{"name": "clip.webm", "tag": "[img-0: clip.webm]", "data": "data:video/webm;base64," + base64.StdEncoding.EncodeToString(data)}},
		})
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, string(body)
	}
	dir, err := paths.ChatImagesDir(project.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if status, body := send("mpeg4.mp4"); status != http.StatusBadRequest || !strings.Contains(body, "H.264") {
		t.Fatalf("unsupported codec: %d %s", status, body)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("a refused video left files: %v", left)
	}
	status, body := send("vp9.webm")
	if status != http.StatusOK || !strings.Contains(body, `"mime":"video/webm"`) {
		t.Fatalf("send: %d %s", status, body)
	}
	sent := <-requests
	if strings.Count(sent, `"media_type":"image/jpeg"`) != 2 || !strings.Contains(sent, "contact sheets") {
		t.Fatal("contact sheets missing from the request")
	}
	request, _ := http.NewRequest(http.MethodGet, base+"/"+chat.ID+"/images/0", nil)
	request.Header.Set("Range", "bytes=0-3")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusPartialContent || response.Header.Get("Content-Type") != "video/webm" {
		t.Fatalf("video served with %d %s", response.StatusCode, response.Header.Get("Content-Type"))
	}
	remove, _ := http.NewRequest(http.MethodDelete, base+"/"+chat.ID, nil)
	response, err = http.DefaultClient.Do(remove)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if left, _ := os.ReadDir(dir); response.StatusCode != http.StatusNoContent || len(left) != 0 {
		t.Fatalf("delete: %d, left %v", response.StatusCode, left)
	}
}

func TestVideoFollowsRenamedChat(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	project := strings.Repeat("a", 64)
	dir, err := paths.ChatImagesDir(project)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "old.0.mp4")
	copyVideoFixture(t, "h264.mp4", source)
	if _, err := video.CachedSheets(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	session := &chatstore.Session{ImageFiles: map[int]string{0: source}}
	if err := chatstore.MigrateImagePathsAfterChatRename(project, session, "old", "new"); err != nil {
		t.Fatal(err)
	}
	moved := session.ImageFiles[0]
	if filepath.Base(moved) != "new.0.mp4" {
		t.Fatalf("moved to %s", moved)
	}
	if _, err := os.Stat(moved + ".frames"); err != nil {
		t.Fatal(err)
	}
	chatstore.PruneUnreferencedSessionImages(session)
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

func TestDroppedVideoKeepsItsType(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clip.mov")
	copyVideoFixture(t, "hevc.mov", path)
	files, err := clipboard.ReadDroppedFiles([]string{path})
	if err != nil || len(files) != 1 || !strings.HasPrefix(files[0].Data, "data:video/quicktime;base64,") {
		t.Fatalf("%d files, %v", len(files), err)
	}
}

func TestReadVideoOrchestrate(t *testing.T) {
	source := `package main
import ("sdk"; "strings")
func main() {
 r, err := sdk.ReadVideo("clip.mp4", 3, 5, "inspect clip")
 if err != nil { panic(err) }
 if r.Type != "video" || r.MIMEType != "video/mp4" || r.Width != 320 || !strings.Contains(r.Content, "from 0:03.0 to 0:05.0") { panic(r.Content) }
 if _, err := sdk.ReadFile("clip.mp4", "read clip"); err == nil || !strings.Contains(err.Error(), "readVideo") { panic("readFile accepted a video") }
}`
	args, err := json.Marshal(map[string]string{"source": source, "intent": "inspect video"})
	if err != nil {
		t.Fatal(err)
	}
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: []llm.AssistantTurnResult{
		{ToolCalls: []llm.AssistantToolCall{{ID: "video", Name: "orchestrate", Arguments: string(args)}}},
		{Content: "seen"},
	}}
	rt := newTurnLoopRuntime(t, backend, nil, func(r *agentruntime.Runtime) {
		copyVideoFixture(t, "h264.mp4", filepath.Join(r.ProjRoot, "clip.mp4"))
	})
	if err := rt.RunAgentTurnsForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, message := range rt.Session.Messages {
		if message.Role == "tool" && message.ToolCallID == "video" {
			if len(message.ToolImages) != 1 || message.ToolImages[0].MIMEType != "image/jpeg" {
				t.Fatalf("missing sheet: %s", message.Content)
			}
			return
		}
	}
	t.Fatal("tool result missing")
}
