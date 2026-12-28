package widgets

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
)

const (
	TypeGallery  = "gallery"
	TypeVideo    = "video"
	TypeHTML     = "html"
	IDLength     = 8
	MaxItems     = 100
	MaxItemBytes = 256 << 20
	MaxPageBytes = 8 << 20
)

var ErrNotFound = errors.New("widget not found")

type Item struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	File   string `json:"file"`
	MIME   string `json:"mime"`
	Size   int64  `json:"size"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
	SHA256 string `json:"sha256"`
}

type Widget struct {
	ID        string     `json:"id,omitempty"`
	Type      string     `json:"type"`
	Title     string     `json:"title,omitempty"`
	Intent    string     `json:"intent,omitempty"`
	Network   []Endpoint `json:"network,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	Items     []Item     `json:"items"`
}

// Embed is the fenced block the agent writes in a reply to show the widget.
func Embed(id string) string {
	return "```widget\n" + id + "\n```"
}

// ValidID reports whether raw has the shape of a widget ID.
func ValidID(raw string) bool {
	if len(raw) != IDLength {
		return false
	}
	_, err := hex.DecodeString(raw)
	return err == nil
}

// Create copies the files into the chat's widget folder and records a new widget.
func Create(projectHex, chatID string, details Details, sources []string, now time.Time) (Widget, error) {
	if len(sources) == 0 {
		return Widget{}, errors.New("at least one item is required")
	}
	if len(sources) > MaxItems {
		return Widget{}, fmt.Errorf("at most %d items are allowed", MaxItems)
	}
	items := make([]Item, len(sources))
	contents := make([][]byte, len(sources))
	for i, source := range sources {
		item, data, err := readItem(source)
		if err != nil {
			return Widget{}, err
		}
		if dir, err := MediaDir(projectHex, chatID); err == nil && filepath.Dir(source) == dir {
			item.Source = MediaScheme + item.Name
		}
		items[i], contents[i] = item, data
	}
	return record(projectHex, chatID, details, items, contents, now)
}

// CreatePage records a widget showing an HTML page given as text.
func CreatePage(projectHex, chatID string, details Details, html string, now time.Time) (Widget, error) {
	if strings.TrimSpace(html) == "" {
		return Widget{}, errors.New("the HTML page is empty")
	}
	data := []byte(html)
	return record(projectHex, chatID, details, []Item{newItem("page.html", "", data)}, [][]byte{data}, now)
}

func record(projectHex, chatID string, details Details, items []Item, contents [][]byte, now time.Time) (Widget, error) {
	details, err := details.clean()
	if err != nil {
		return Widget{}, err
	}
	dir, err := Dir(projectHex, chatID)
	if err != nil {
		return Widget{}, err
	}
	widget := Widget{Title: details.Title, Intent: details.Intent, Network: details.Network, CreatedAt: now.UTC().Truncate(time.Second), Items: items}
	widget.Type, err = typeOf(widget.Items)
	if err != nil {
		return Widget{}, err
	}
	if len(widget.Network) > 0 && widget.Type != TypeHTML {
		return Widget{}, errors.New("only HTML widgets can declare network endpoints")
	}
	err = withLock(dir, func() error {
		index, err := readIndex(dir)
		if err != nil {
			return err
		}
		for i, item := range widget.Items {
			if err := storeFile(dir, item, contents[i]); err != nil {
				return err
			}
		}
		widget.ID, err = newID(widget, index)
		if err != nil {
			return err
		}
		return writeIndex(dir, append(index, widget))
	})
	return widget, err
}

func readItem(source string) (Item, []byte, error) {
	info, err := os.Stat(source)
	if err != nil {
		return Item{}, nil, err
	}
	if !info.Mode().IsRegular() {
		return Item{}, nil, fmt.Errorf("%s is not a regular file", source)
	}
	if info.Size() > MaxItemBytes {
		return Item{}, nil, fmt.Errorf("%s is larger than %d MiB", filepath.Base(source), MaxItemBytes>>20)
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return Item{}, nil, err
	}
	return newItem(filepath.Base(source), source, data), data, nil
}

func newItem(name, source string, data []byte) Item {
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	item := Item{Name: name, Source: source, MIME: mediaMIME(name, http.DetectContentType(data)), Size: int64(len(data)), SHA256: hash}
	item.File = hash + strings.ToLower(filepath.Ext(name))
	if kindOf(item) == KindImage {
		item.File = hash + imagegen.Extension(data)
		item.Width, item.Height, _ = imagegen.Dimensions(data)
	}
	return item
}

// newID takes the first IDLength hex digits of the widget's SHA-256, appending
// zero bytes to the hashed input until the ID is unique in the chat.
func newID(widget Widget, index []Widget) (string, error) {
	widget.ID = ""
	data, err := json.Marshal(widget)
	if err != nil {
		return "", err
	}
	taken := make(map[string]bool, len(index))
	for _, existing := range index {
		taken[existing.ID] = true
	}
	for range 1 << 16 {
		sum := sha256.Sum256(data)
		id := hex.EncodeToString(sum[:])[:IDLength]
		if !taken[id] {
			return id, nil
		}
		data = append(data, 0)
	}
	return "", errors.New("no free widget id")
}
