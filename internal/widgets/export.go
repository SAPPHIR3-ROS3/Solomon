package widgets

import (
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets/standalone"
)

// ExportItem returns the file name and contents of an item saved outside the
// conversation. Pages are made to work on their own, without network access.
func ExportItem(widget Widget, item Item, data []byte) (string, []byte) {
	name := filepath.Base(item.Name)
	switch kindOf(item) {
	case KindPage:
		if item.Source == "" {
			name = "page.html"
			if widget.Title != "" {
				name = imagegen.Slug(widget.Title) + ".html"
			}
		}
		title := widget.Title
		if title == "" {
			title = name
		}
		return name, []byte(standalone.Page(title, string(data)))
	case KindImage:
		name = strings.TrimSuffix(name, filepath.Ext(name)) + filepath.Ext(item.File)
	}
	return name, data
}
