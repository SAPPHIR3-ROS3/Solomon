package widgets

import (
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
)

// standalonePage gives an exported page what the chat provides around it: the
// default theme and a solomon object that uses the browser's own fetch.
const standalonePage = `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><style>:root{color-scheme:dark;--color-canvas:#061c3b;--color-surface:#082a54;--color-surface-raised:#0d3566;--color-border:#174875;--color-text:#e8e5df;--color-text-muted:#9ca3aa;--color-accent:#3b8fd1;--color-accent-contrast:#10223e;--color-danger:#a83b3b;--color-success:#237a52}body{margin:0;background:var(--color-canvas);color:var(--color-text);font:14px/1.5 Geist,system-ui,sans-serif}</style><script>window.solomon={reply(){},fetch:url=>window.fetch(url)}</script>
`

// ExportItem returns the file name and contents of an item saved outside the
// conversation. Pages written by the agent are made to work on their own.
func ExportItem(widget Widget, item Item, data []byte) (string, []byte) {
	if kindOf(item) == KindPage && item.Source == "" {
		name := "page"
		if widget.Title != "" {
			name = imagegen.Slug(widget.Title)
		}
		return name + ".html", append([]byte(standalonePage), data...)
	}
	name := filepath.Base(item.Name)
	if kindOf(item) == KindImage {
		name = strings.TrimSuffix(name, filepath.Ext(name)) + filepath.Ext(item.File)
	}
	return name, data
}
