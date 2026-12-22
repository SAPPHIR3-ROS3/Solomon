package widgets

import (
	"os"
	"path/filepath"
	"strings"
)

// MediaScheme prefixes the paths of files kept in the media folder of a conversation.
const MediaScheme = "chat://"

const mediaDirName = "media"

// MediaDir is the folder holding the images generated in a conversation.
func MediaDir(projectHex, chatID string) (string, error) {
	return chatFolder(projectHex, chatID, mediaDirName)
}

// MediaName returns the file name of a conversation media path; it is empty for the folder itself.
func MediaName(path string) (string, bool) {
	name, ok := strings.CutPrefix(strings.TrimSpace(path), MediaScheme)
	name = strings.Trim(name, "/")
	if !ok || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return "", false
	}
	return name, true
}

func moveFolder(projectHex, oldID, newID, name string) error {
	from, err := chatFolder(projectHex, oldID, name)
	if err != nil {
		return err
	}
	to, err := chatFolder(projectHex, newID, name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(from); os.IsNotExist(err) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	return os.Rename(from, to)
}
