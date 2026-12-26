package agentruntime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/clipboard"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/video"
)

const maxPastedImageBytes = 5 << 20

func (r *Runtime) replClipboardFileTags() (string, bool) {
	files, err := clipboard.Files(context.Background())
	if err != nil || len(files) == 0 {
		return "", false
	}
	return r.attachReplFiles(files), true
}

func (r *Runtime) replPastedMediaTags(text string) (string, bool) {
	files := clipboard.FilesInText(text)
	if len(files) == 0 {
		return "", false
	}
	for _, path := range files {
		if !images.FileHasImagePayload(path) {
			return "", false
		}
	}
	return r.attachReplFiles(files), true
}

func (r *Runtime) attachReplFiles(files []string) string {
	tags := make([]string, 0, len(files))
	for _, path := range files {
		tag, err := r.attachReplMedia(path)
		if err != nil {
			tag = r.attachReplFile(path)
		}
		tags = append(tags, tag)
	}
	return strings.Join(tags, " ") + " "
}

func (r *Runtime) attachReplMedia(path string) (string, error) {
	extension, limit := ".png", int64(maxPastedImageBytes)
	mime, isVideo := video.FileMIME(path)
	if isVideo {
		extension, limit = video.Extension(mime), video.MaxBytes
	} else if !images.FileHasImagePayload(path) {
		return "", fmt.Errorf("not an image or a video")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.Size() > limit {
		return "", fmt.Errorf("file exceeds the %d MiB limit", limit>>20)
	}
	if isVideo {
		if _, err := video.Probe(path); err != nil {
			return "", err
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	dir, err := paths.ChatImagesDir(r.ProjHex)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	var target string
	var seq int
	r.mutateSession(func(s *chatstore.Session) {
		if s.ID == "" {
			s.ID = chatstore.NewPlaceholderChatID(time.Now())
		}
		seq = s.ImageSeq
		target = filepath.Join(dir, fmt.Sprintf("%s.%d%s", s.ID, seq, extension))
		if err = os.WriteFile(target, data, 0o600); err != nil {
			return
		}
		s.ImageSeq++
		if s.ImageFiles == nil {
			s.ImageFiles = make(map[int]string)
		}
		s.ImageFiles[seq] = target
		s.LastMessageAt = time.Now()
	})
	if err != nil {
		return "", err
	}
	return llm.ImagePlaceholder(seq, target), nil
}

func (r *Runtime) attachReplFile(path string) string {
	name := strings.NewReplacer("[", "_", "]", "_", "\r", "_", "\n", "_", "\\", "_").Replace(filepath.Base(path))
	var tag string
	r.mutateSession(func(s *chatstore.Session) {
		if s.FileAttachments == nil {
			s.FileAttachments = make(map[string]string)
		}
		for index := len(s.FileAttachments); ; index++ {
			tag = fmt.Sprintf("[file-%d: %s]", index, name)
			if _, used := s.FileAttachments[tag]; !used {
				break
			}
		}
		s.FileAttachments[tag] = path
	})
	return tag
}
