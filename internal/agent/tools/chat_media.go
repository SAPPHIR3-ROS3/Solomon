package tools

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

const maxNameAttempts = 100

var (
	errChatMediaReadOnly = errors.New("chat:// files are managed by the conversation; use exportMedia to save a copy elsewhere")
	errMediaOutputPath   = errors.New("outputPath is not supported: images are kept in the conversation; use exportMedia to save them elsewhere")
)

func isChatMedia(path string) bool {
	return strings.HasPrefix(strings.TrimSpace(path), widgets.MediaScheme)
}

func chatMediaDir(env *Env) (string, error) {
	projectHex, chatID, err := widgetChat(env)
	if err != nil {
		return "", err
	}
	return widgets.MediaDir(projectHex, chatID)
}

func chatMediaPath(env *Env, path string) (string, error) {
	name, ok := widgets.MediaName(path)
	if !ok {
		return "", fmt.Errorf("%q is not a valid conversation media path", path)
	}
	dir, err := chatMediaDir(env)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

func numberedPath(path string, attempt int) string {
	if attempt == 1 {
		return path
	}
	ext := filepath.Ext(path)
	return fmt.Sprintf("%s-%d%s", strings.TrimSuffix(path, ext), attempt, ext)
}

func writeNumbered(path string, data []byte) (string, error) {
	for attempt := 1; attempt <= maxNameAttempts; attempt++ {
		candidate := numberedPath(path, attempt)
		err := imagegen.WriteNew(candidate, data)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return candidate, err
	}
	return "", fmt.Errorf("no free file name for %s", filepath.Base(path))
}
