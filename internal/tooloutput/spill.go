package tooloutput

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

var spillNameSanitizer = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func sanitizeSpillToken(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "none"
	}
	return spillNameSanitizer.ReplaceAllString(s, "_")
}

func writeSpill(projectHex, sessionID, toolCallID, toolName string, data []byte) (string, error) {
	dir, err := chatstore.TempDir(projectHex)
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "tool spill temp dir resolve failed", logging.LogOptions{Params: map[string]any{"project": projectHex, "err": err.Error()}})
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "tool spill mkdir failed", logging.LogOptions{Params: map[string]any{"dir": dir, "err": err.Error()}})
		return "", err
	}
	ext := ".txt"
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		ext = ".json"
	}
	name := fmt.Sprintf("%s-%s-%s-%d-*%s",
		sanitizeSpillToken(sessionID),
		sanitizeSpillToken(toolCallID),
		sanitizeSpillToken(toolName),
		time.Now().UnixNano(),
		ext,
	)
	path, err := createSpill(dir, name, data)
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "tool spill write failed", logging.LogOptions{Params: map[string]any{"path": path, "err": err.Error()}})
		return "", err
	}
	return path, nil
}

func createSpill(dir, pattern string, data []byte) (string, error) {
	file, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return filepath.Join(dir, pattern), err
	}
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(file.Name())
	}
	return file.Name(), err
}

func (s *Service) OpenSpill(sessionID, path string) (*os.File, error) {
	path = filepath.Clean(path)
	dir, err := chatstore.TempDir(s.projectHex)
	if err != nil {
		return nil, err
	}
	if sessionID == "" || filepath.Dir(path) != filepath.Clean(dir) || !s.ownsSpill(sessionID, filepath.Base(path)) {
		return nil, os.ErrNotExist
	}
	expected, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !expected.Mode().IsRegular() {
		return nil, os.ErrNotExist
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !os.SameFile(info, expected) {
		f.Close()
		return nil, os.ErrNotExist
	}
	logging.Log(logging.INFO_LOG_LEVEL, "tool original reopened", logging.LogOptions{Params: map[string]any{"session": sessionID, "path": path}})
	return f, nil
}

func (s *Service) ownsSpill(sessionID, name string) bool {
	if spillBelongsTo(name, []string{sessionID}) {
		return true
	}
	aliases, err := chatstore.ChatAliases(s.projectHex, sessionID)
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "tool spill chat aliases failed", logging.LogOptions{Params: map[string]any{"session": sessionID, "err": err.Error()}})
		return false
	}
	return spillBelongsTo(name, aliases)
}

func spillBelongsTo(name string, chatIDs []string) bool {
	for _, id := range chatIDs {
		if id != "" && strings.HasPrefix(name, sanitizeSpillToken(id)+"-") {
			return true
		}
	}
	return false
}
