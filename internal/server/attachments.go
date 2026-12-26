package server

import (
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/atmention"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/video"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const imageExtension = ".png"

var imageTagPattern = regexp.MustCompile(`\[img-(\d+)\]`)

func (a *chatAPI) handleChatImage(w http.ResponseWriter, r *http.Request, projectID, chatID string, seq int) {
	var filePath string
	if sess, err := chatstore.ReadSessionView(projectID, chatID); err == nil {
		filePath = sess.ImageFiles[seq]
	} else if sub, subErr := chatstore.FindSubSessionByID(projectID, chatID); subErr == nil {
		filePath = sub.ImageFiles[seq]
	}
	if filePath == "" || !isSafeProjectImagePath(projectID, filePath) {
		writeAPIError(w, http.StatusNotFound, os.ErrNotExist)
		return
	}
	if mime, ok := video.FileMIME(filePath); ok {
		serveVideoFile(w, r, filePath, mime)
		return
	}
	b, err := os.ReadFile(filePath)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, err)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(b))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

func generatedImagesForAPI(projectID, ownerID string, source []chatstore.Message, toolIndex int) []apiImage {
	var out []apiImage
	for mediaIndex, item := range source[toolIndex].ToolImages {
		if !isGeneratedMedia(item) {
			continue
		}
		out = append(out, apiImage{
			MIME: item.MIMEType,
			Name: filepath.Base(item.Path),
			URL:  fmt.Sprintf("%s/%s/chats/%s/media/%d/%d", chatAPIPath, url.PathEscape(projectID), url.PathEscape(ownerID), toolIndex, mediaIndex),
		})
	}
	return out
}

func isGeneratedMedia(item images.Attachment) bool {
	return item.Generated && ((len(item.Data) > 0 && strings.HasPrefix(item.MIMEType, "image/")) || isStoredVideo(item))
}

func isStoredVideo(item images.Attachment) bool {
	name, ok := widgets.MediaName(item.Path)
	return ok && name != "" && strings.HasPrefix(item.MIMEType, "video/")
}

func serveStoredVideo(w http.ResponseWriter, r *http.Request, projectID, chatID string, item images.Attachment) {
	name, _ := widgets.MediaName(item.Path)
	dir, err := widgets.MediaDir(projectID, widgets.RootChat(projectID, chatID))
	if err != nil {
		writeAPIError(w, http.StatusNotFound, err)
		return
	}
	serveVideoFile(w, r, filepath.Join(dir, name), item.MIMEType)
}

func serveVideoFile(w http.ResponseWriter, r *http.Request, path, mime string) {
	file, err := os.Open(path)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, os.ErrNotExist)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		writeAPIError(w, http.StatusNotFound, os.ErrNotExist)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, "", info.ModTime(), file)
}

func (a *chatAPI) handleChatMedia(w http.ResponseWriter, r *http.Request, projectID, chatID string, messageIndex, mediaIndex int) {
	var messages []chatstore.Message
	if sess, err := chatstore.ReadSessionView(projectID, chatID); err == nil {
		messages = sess.Messages
	} else if sub, subErr := chatstore.FindSubSessionByID(projectID, chatID); subErr == nil {
		messages = sub.Messages
	}
	if messageIndex >= len(messages) || mediaIndex >= len(messages[messageIndex].ToolImages) || !isGeneratedMedia(messages[messageIndex].ToolImages[mediaIndex]) {
		writeAPIError(w, http.StatusNotFound, os.ErrNotExist)
		return
	}
	item := messages[messageIndex].ToolImages[mediaIndex]
	if isStoredVideo(item) {
		serveStoredVideo(w, r, projectID, chatID, item)
		return
	}
	w.Header().Set("Content-Type", item.MIMEType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(item.Data)
}

func isSafeProjectImagePath(projectID, filePath string) bool {
	root, err := paths.ChatImagesDir(projectID)
	if err != nil {
		return false
	}
	base, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	candidate, err := filepath.Abs(filePath)
	if err != nil {
		return false
	}
	relative, err := filepath.Rel(base, candidate)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func (a *chatAPI) attachIncomingImages(projectID string, sess *chatstore.Session, content string, incoming []incomingImage) (string, error) {
	if len(incoming) == 0 {
		return content, nil
	}
	tags := imageTagPattern.FindAllStringSubmatch(content, -1)
	created := make([]string, 0, len(incoming))
	cleanup := func() {
		for _, path := range created {
			_ = chatstore.RemoveImageFile(path)
		}
	}
	nextSeq := sess.ImageSeq
	nextContent := content
	addedFiles := make(map[int]string, len(incoming))
	for index, incomingImage := range incoming {
		dataURL := strings.TrimSpace(incomingImage.Data)
		if dataURL == "" {
			dataURL = strings.TrimSpace(incomingImage.URL)
		}
		data, err := decodeImageDataURL(dataURL)
		if err != nil {
			cleanup()
			return content, err
		}
		extension, err := attachmentExtension(data)
		if err != nil {
			cleanup()
			return content, err
		}
		seq := nextSeq
		nextSeq++
		filePath, err := writeIncomingImage(projectID, sess.ID, seq, data, extension)
		if err != nil {
			cleanup()
			return content, err
		}
		created = append(created, filePath)
		if extension != imageExtension {
			if _, err := video.Probe(filePath); err != nil {
				cleanup()
				return content, fmt.Errorf("video attachment %s: %w", filepath.Base(incomingImage.Name), err)
			}
		}
		addedFiles[seq] = filePath
		if incomingImage.Tag != "" {
			if !strings.Contains(nextContent, incomingImage.Tag) {
				cleanup()
				return content, errors.New("image attachment tag is missing from content")
			}
			label := strings.NewReplacer("[", "_", "]", "_", "\n", "_", "\r", "_").Replace(filepath.Base(incomingImage.Name))
			nextContent = strings.Replace(nextContent, incomingImage.Tag, images.VisibleTag(seq)+imageAttachmentLabel(incomingImage.Tag, label), 1)
		} else if index < len(tags) {
			nextContent = strings.ReplaceAll(nextContent, tags[index][0], images.VisibleTag(seq))
		} else {
			nextContent = strings.TrimSpace(nextContent + " " + images.VisibleTag(seq))
		}
	}
	if sess.ImageFiles == nil {
		sess.ImageFiles = make(map[int]string, len(addedFiles))
	}
	for seq, filePath := range addedFiles {
		sess.ImageFiles[seq] = filePath
	}
	sess.ImageSeq = nextSeq
	return nextContent, nil
}

func attachmentExtension(data []byte) (string, error) {
	if _, ok := images.MIMEForBinary(data); ok {
		return imageExtension, nil
	}
	mime, ok := video.MIME(data)
	if !ok {
		return "", errors.New("unsupported image or video attachment")
	}
	if len(data) > video.MaxBytes {
		return "", errors.New("a video attachment must be at most 64 MiB")
	}
	return video.Extension(mime), nil
}

func writeIncomingImage(projectID, chatID string, seq int, data []byte, extension string) (string, error) {
	stamp := time.Now().UTC()
	for attempt := 0; attempt < 1000; attempt++ {
		filePath, err := paths.ImagePath(projectID, chatID, seq, stamp)
		if err != nil {
			return "", err
		}
		filePath = strings.TrimSuffix(filePath, imageExtension) + extension
		if err := os.MkdirAll(filepath.Dir(filePath), 0o700); err != nil {
			return "", err
		}
		file, err := os.OpenFile(filePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			stamp = stamp.Add(time.Millisecond)
			continue
		}
		if err != nil {
			return "", err
		}
		_, writeErr := file.Write(data)
		closeErr := file.Close()
		if writeErr != nil {
			_ = os.Remove(filePath)
			return "", writeErr
		}
		if closeErr != nil {
			_ = os.Remove(filePath)
			return "", closeErr
		}
		return filePath, nil
	}
	return "", errors.New("unable to allocate a unique image path")
}

func cloneImageFiles(files map[int]string) map[int]string {
	if len(files) == 0 {
		return nil
	}
	clone := make(map[int]string, len(files))
	for seq, filePath := range files {
		clone[seq] = filePath
	}
	return clone
}

func restoreAttachedImages(sess *chatstore.Session, previous map[int]string, previousSeq int) {
	if sess == nil {
		return
	}
	for seq, filePath := range sess.ImageFiles {
		if previous[seq] != filePath {
			_ = chatstore.RemoveImageFile(filePath)
		}
	}
	sess.ImageFiles = cloneImageFiles(previous)
	sess.ImageSeq = previousSeq
}

func decodeImageDataURL(value string) ([]byte, error) {
	if !strings.HasPrefix(value, "data:") {
		return nil, errors.New("image attachment must be a data URL")
	}
	parts := strings.SplitN(value, ",", 2)
	if len(parts) != 2 || !strings.Contains(parts[0], ";base64") {
		return nil, errors.New("invalid image data URL")
	}
	data, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid image data")
	}
	if len(data) == 0 {
		return nil, errors.New("empty image attachment")
	}
	return data, nil
}

func incomingClips(values []incomingClip) []atmention.TerminalClip {
	out := make([]atmention.TerminalClip, 0, len(values))
	for _, value := range values {
		out = append(out, atmention.TerminalClip{End: value.End, Start: value.Start, Tag: value.Tag, Text: value.Text})
	}
	return out
}

func imageAttachmentLabel(tag, name string) string {
	if imageTagPattern.MatchString(tag) {
		return ""
	}
	return " (" + name + ")"
}
