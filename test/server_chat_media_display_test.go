package test

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

func TestServerRuntime_chatDisplayServesGeneratedToolImages(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()

	projectResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects", map[string]string{"path": t.TempDir()})
	var created struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	decodeServerTestJSON(t, projectResponse, &created)
	chatResponse := postJSONForServerTest(t, server.URL+"/__solomon/projects/"+created.Project.ID+"/chats", map[string]string{})
	var createdChat struct {
		ID string `json:"id"`
	}
	decodeServerTestJSON(t, chatResponse, &createdChat)

	data := testPNG(t)
	sess, err := chatstore.ReadSession(created.Project.ID, createdChat.ID)
	if err != nil {
		t.Fatal(err)
	}
	sess.Messages = []chatstore.Message{
		{Role: "user", Content: "a fox"},
		{Role: "assistant", ToolCalls: []chatstore.ToolCall{{ID: "call-1", Name: "orchestrate", Arguments: "{}"}}},
		{Role: "tool", ToolCallID: "call-1", Content: "{}", ToolImages: []images.Attachment{
			{Path: "/project/notes.png", MediaType: "image", PresentationOnly: true, MIMEType: "image/png", Data: data},
			{Path: "chat://fox.mp4", MediaType: "video", PresentationOnly: true, Generated: true, MIMEType: "video/mp4"},
			{Path: "/project/images/fox.png", MediaType: "image", PresentationOnly: true, Generated: true, MIMEType: "image/png", Data: data},
		}},
		{Role: "assistant", Content: "Here is your fox."},
	}
	if err := chatstore.WriteSession(created.Project.ID, sess); err != nil {
		t.Fatal(err)
	}

	response, err := http.Get(server.URL + "/__solomon/projects/" + created.Project.ID + "/chats/" + createdChat.ID)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Messages []struct {
			Images    []struct{} `json:"images"`
			Role      string     `json:"role"`
			ToolCalls []struct {
				Images []struct {
					MIME string `json:"mime"`
					Name string `json:"name"`
					URL  string `json:"url"`
				} `json:"images"`
			} `json:"toolCalls"`
		} `json:"messages"`
	}
	decodeServerTestJSON(t, response, &payload)
	if len(payload.Messages) != 3 || len(payload.Messages[1].ToolCalls) != 1 || len(payload.Messages[1].Images) != 0 {
		t.Fatalf("unexpected messages %+v", payload.Messages)
	}
	toolImages := payload.Messages[1].ToolCalls[0].Images
	if len(toolImages) != 2 || toolImages[0].Name != "fox.mp4" || toolImages[0].MIME != "video/mp4" || toolImages[1].Name != "fox.png" {
		t.Fatalf("unexpected tool images %+v", toolImages)
	}
	if missing, err := http.Get(server.URL + toolImages[0].URL); err != nil || missing.StatusCode != http.StatusNotFound {
		t.Fatalf("expected a missing video, got %v %v", missing, err)
	}
	media, err := widgets.MediaDir(created.Project.ID, createdChat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(media, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(media, "fox.mp4"), testMP4(), 0o600); err != nil {
		t.Fatal(err)
	}
	request, _ := http.NewRequest(http.MethodGet, server.URL+toolImages[0].URL, nil)
	request.Header.Set("Range", "bytes=4-7")
	video, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer video.Body.Close()
	if part, _ := io.ReadAll(video.Body); video.StatusCode != http.StatusPartialContent || string(part) != "ftyp" || video.Header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("unexpected video part %d %q", video.StatusCode, part)
	}
	image, err := http.Get(server.URL + toolImages[1].URL)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Body.Close()
	body, _ := io.ReadAll(image.Body)
	if image.StatusCode != http.StatusOK || !bytes.Equal(body, data) {
		t.Fatalf("media status %d, %d bytes", image.StatusCode, len(body))
	}
}
