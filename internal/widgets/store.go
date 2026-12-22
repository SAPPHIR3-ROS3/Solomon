package widgets

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/gofrs/flock"
)

const (
	dirName   = "widgets"
	filesName = "files"
	indexName = "widgets.json"
)

// Dir is the folder holding the widgets of a conversation.
func Dir(projectHex, chatID string) (string, error) {
	return chatFolder(projectHex, chatID, dirName)
}

func chatFolder(projectHex, chatID, name string) (string, error) {
	if chatID == "" || filepath.Base(chatID) != chatID || chatID == "." || chatID == ".." {
		return "", errors.New("widgets need a saved chat")
	}
	chats, err := chatstore.ChatsDir(projectHex)
	if err != nil {
		return "", err
	}
	return filepath.Join(chats, chatID, name), nil
}

// List returns the widgets of a conversation in creation order.
func List(projectHex, chatID string) ([]Widget, error) {
	dir, err := Dir(projectHex, chatID)
	if err != nil {
		return nil, err
	}
	return readIndex(dir)
}

// Get returns a widget by ID.
func Get(projectHex, chatID, id string) (Widget, error) {
	list, err := List(projectHex, chatID)
	if err != nil {
		return Widget{}, err
	}
	for _, widget := range list {
		if widget.ID == id {
			return widget, nil
		}
	}
	return Widget{}, ErrNotFound
}

// ItemPath is the stored copy of an item.
func ItemPath(projectHex, chatID string, item Item) (string, error) {
	dir, err := Dir(projectHex, chatID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, filesName, item.File), nil
}

// ReadItem returns an item's stored bytes, failing when they no longer match its SHA-256.
func ReadItem(projectHex, chatID string, item Item) ([]byte, error) {
	path, err := ItemPath(projectHex, chatID, item)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s is missing", item.Name)
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != item.SHA256 {
		return nil, fmt.Errorf("%s has changed", item.Name)
	}
	return data, nil
}

// Verify checks every stored item against its SHA-256.
func Verify(projectHex, chatID string, widget Widget) error {
	for _, item := range widget.Items {
		if _, err := ReadItem(projectHex, chatID, item); err != nil {
			return err
		}
	}
	return nil
}

// RenameChat moves the widgets and media when a chat gets its final ID.
func RenameChat(projectHex, oldID, newID string) error {
	var failures []error
	for _, name := range []string{dirName, mediaDirName} {
		failures = append(failures, moveFolder(projectHex, oldID, newID, name))
	}
	if folder, err := chatFolder(projectHex, oldID, ""); err == nil {
		_ = os.Remove(folder)
	}
	return errors.Join(failures...)
}

// RemoveChat deletes the widgets and media of a conversation.
func RemoveChat(projectHex, chatID string) error {
	folder, err := chatFolder(projectHex, chatID, "")
	if err != nil {
		return err
	}
	var failures []error
	for _, name := range []string{dirName, mediaDirName} {
		failures = append(failures, os.RemoveAll(filepath.Join(folder, name)))
	}
	_ = os.Remove(folder)
	return errors.Join(failures...)
}

func withLock(dir string, fn func() error) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	lock := flock.New(filepath.Join(dir, ".lock"))
	if err := lock.Lock(); err != nil {
		return err
	}
	defer lock.Unlock()
	return fn()
}

func readIndex(dir string) ([]Widget, error) {
	data, err := os.ReadFile(filepath.Join(dir, indexName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []Widget
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("read widgets: %w", err)
	}
	return list, nil
}

func writeIndex(dir string, list []Widget) error {
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, indexName+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, indexName))
}

func storeFile(dir string, item Item, data []byte) error {
	path := filepath.Join(dir, filesName, item.File)
	if current, err := os.ReadFile(path); err == nil {
		sum := sha256.Sum256(current)
		if hex.EncodeToString(sum[:]) == item.SHA256 {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), item.File+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
