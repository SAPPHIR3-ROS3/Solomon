package server

import (
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/clipboard"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

func attachIncomingFiles(projectID string, sess *chatstore.Session, content string, files []incomingImage) (string, error) {
	if len(files) == 0 {
		return content, nil
	}
	root, err := paths.ProjectRoot(projectID)
	if err != nil {
		return content, err
	}
	root = filepath.Join(root, "chats", "attachments")
	if err = os.MkdirAll(root, 0700); err != nil {
		return content, err
	}
	var created []string
	committed := false
	defer func() {
		if !committed {
			for _, dir := range created {
				_ = os.RemoveAll(dir)
			}
		}
	}()
	added := map[string]string{}
	total := 0
	for index, file := range files {
		name := strings.NewReplacer("[", "_", "]", "_", "\r", "_", "\n", "_", "\\", "_").Replace(filepath.Base(file.Name))
		if name == "" || name == "." || name == ".." {
			return content, errors.New("attachment filename is required")
		}
		if file.Tag != "" && !strings.Contains(content, file.Tag) {
			return content, errors.New("file attachment tag is missing from content")
		}
		value := file.Data
		if value == "" {
			value = file.URL
		}
		header, body, ok := strings.Cut(value, ",")
		if !ok || !strings.HasPrefix(header, "data:") || !strings.HasSuffix(header, ";base64") {
			return content, errors.New("file attachment must be a base64 data URL")
		}
		data, err := base64.StdEncoding.DecodeString(body)
		if err != nil {
			return content, errors.New("invalid file attachment data")
		}
		total += len(data)
		if len(data) > 5<<20 || total > 20<<20 {
			return content, errors.New("attachments exceed the 5 MiB per file or 20 MiB total limit")
		}
		dir, err := os.MkdirTemp(root, "file-")
		if err != nil {
			return content, err
		}
		created = append(created, dir)
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			return content, err
		}
		prefix := "file"
		if strings.HasPrefix(file.Tag, "[chat-") {
			prefix = "chat"
		}
		tag := fmt.Sprintf("[%s-%d-%d: %s]", prefix, time.Now().UnixNano(), index, name)
		if file.Tag == "" {
			content = strings.TrimSpace(content + " " + tag)
		} else {
			content = strings.Replace(content, file.Tag, tag, 1)
		}
		added[tag] = path
	}
	if sess.FileAttachments == nil {
		sess.FileAttachments = map[string]string{}
	}
	for tag, path := range added {
		sess.FileAttachments[tag] = path
	}
	committed = true
	return content, nil
}

func (a *projectAPI) handleFilesystemAttachments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var request struct {
		Paths []string `json:"paths"`
	}
	if err := decodeJSONBody(w, r, &request, 1<<20); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	if len(request.Paths) == 0 || len(request.Paths) > 100 {
		writeAPIError(w, http.StatusBadRequest, errors.New("select between 1 and 100 files"))
		return
	}
	files, err := clipboard.ReadDroppedFiles(request.Paths)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, files)
}
