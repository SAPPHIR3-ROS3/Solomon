package test

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/atmention"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/clipboard"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestFileAttachmentsReachAgentAndPersist(t *testing.T) {
	provider := newAnthropicMockServer(t, "/v1/messages", nil, anthropicSSEBody(
		map[string]any{"type": "message_start", "message": map[string]any{"usage": map[string]any{"input_tokens": 1}}},
		map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": "ok"}},
		map[string]any{"type": "message_delta", "usage": map[string]any{"output_tokens": 1}, "delta": map[string]any{"stop_reason": "end_turn"}},
	), 0)
	defer provider.Close()
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	config := fmt.Sprintf("[current]\nprovider = \"test\"\nmodel = \"claude-test\"\n[providers.test]\nbase_url = %q\napi_key = \"test-key\"\napi_protocol = \"anthropic\"\n", provider.URL)
	if err := os.WriteFile(filepath.Join(os.Getenv("SOLOMON_HOME"), "config.toml"), []byte(config), 0600); err != nil {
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
	decodeServerTestJSON(t, postJSONForServerTest(t, base, map[string]string{"title": "Attachments"}), &chat)
	png, err := os.ReadFile("../icon.png")
	if err != nil {
		t.Fatal(err)
	}
	pdf := []byte("%PDF-1.7\nattachment bytes")
	tag := "[file-0: report.pdf]"
	response := postJSONForServerTest(t, base+"/"+chat.ID+"/messages", map[string]any{
		"content": "Inspect " + tag + " [img-0: screen.png]",
		"images":  []map[string]string{{"name": "screen.png", "tag": "[img-0: screen.png]", "data": "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)}},
		"files":   []map[string]string{{"name": "report.pdf", "tag": tag, "data": "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(pdf)}},
	})
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("send: status=%d err=%v body=%s", response.StatusCode, err, body)
	}
	session, err := chatstore.ReadSession(project.Project.ID, chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(session.ImageFiles) != 1 {
		t.Fatalf("image was not attached: %+v", session.ImageFiles)
	}
	if len(session.FileAttachments) != 1 {
		t.Fatalf("attachments not persisted: %+v", session.FileAttachments)
	}
	for savedTag, path := range session.FileAttachments {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != string(pdf) || filepath.Base(path) != "report.pdf" {
			t.Fatalf("file bytes/name: %s %v", path, err)
		}
		found := false
		for _, message := range session.Messages {
			if message.Role == "user" && strings.Contains(message.Content, savedTag) {
				found = true
				if strings.Contains(message.Content, path) {
					t.Fatal("internal path leaked into visible message")
				}
				if !strings.Contains(message.APIContent, path) {
					t.Fatal("agent did not receive attachment path")
				}
			}
		}
		if !found {
			t.Fatal("saved attachment tag missing from transcript")
		}
	}
	reopened, err := http.Get(base + "/" + chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	reopenedBody, err := io.ReadAll(reopened.Body)
	reopened.Body.Close()
	if err != nil || !strings.Contains(string(reopenedBody), "report.pdf") {
		t.Fatalf("reopen: %v %s", err, reopenedBody)
	}
}

func TestNativeDroppedFilesPreserveDocumentsAndRejectDirectories(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report with spaces.pdf")
	if err := os.WriteFile(path, []byte("%PDF-document"), 0600); err != nil {
		t.Fatal(err)
	}
	files, err := clipboard.ReadDroppedFiles([]string{path})
	if err != nil || len(files) != 1 || files[0].Name != filepath.Base(path) || !strings.HasSuffix(files[0].Data, base64.StdEncoding.EncodeToString([]byte("%PDF-document"))) {
		t.Fatalf("native files: %+v %v", files, err)
	}
	if _, err := clipboard.ReadDroppedFiles([]string{filepath.Dir(path)}); err == nil {
		t.Fatal("directory accepted")
	}
}

func TestAttachmentExpansionOnlyIncludesReferencedFiles(t *testing.T) {
	attachments := map[string]string{"[file-1: report.pdf]": "/private/report.pdf", "[file-2: other.txt]": "/private/other.txt"}
	result := atmention.ExpandAttachments("Read [file-1: report.pdf]", "", attachments)
	if !strings.Contains(result, "/private/report.pdf") || strings.Contains(result, "/private/other.txt") {
		t.Fatalf("incorrect expansion: %s", result)
	}
}
