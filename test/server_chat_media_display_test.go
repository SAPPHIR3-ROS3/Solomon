package test

import (
	"bytes"
	"io"
	"net/http"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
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
	if len(toolImages) != 1 || toolImages[0].Name != "fox.png" {
		t.Fatalf("unexpected tool images %+v", toolImages)
	}
	image, err := http.Get(server.URL + toolImages[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Body.Close()
	body, _ := io.ReadAll(image.Body)
	if image.StatusCode != http.StatusOK || !bytes.Equal(body, data) {
		t.Fatalf("media status %d, %d bytes", image.StatusCode, len(body))
	}
}
