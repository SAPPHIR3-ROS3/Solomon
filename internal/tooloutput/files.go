package tooloutput

import (
	"os"
	"path/filepath"

	"solomon/internal/chatstore"
)

func ChatFilePath(projectHex, chatID, name string) (string, error) {
	dir, err := chatstore.TempDir(projectHex)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(dir, sanitizeSpillToken(chatID)+"-"+sanitizeSpillToken(name)), nil
}
