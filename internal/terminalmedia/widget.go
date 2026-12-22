package terminalmedia

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagepreview"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

const (
	thumbWidth  = 16
	thumbHeight = 8
	thumbGap    = 2
	stripIndent = "  "
)

// WidgetScope names the conversation whose widgets a terminal view can show.
type WidgetScope struct {
	ProjectHex string
	ChatID     string
}

func (s WidgetScope) root() string {
	if s.ProjectHex == "" || s.ChatID == "" {
		return ""
	}
	return widgets.RootChat(s.ProjectHex, s.ChatID)
}

// LoadWidget returns a verified widget with the bytes of its items.
func LoadWidget(scope WidgetScope, id string) (widgets.Widget, [][]byte, error) {
	root := scope.root()
	if root == "" {
		return widgets.Widget{}, nil, fmt.Errorf("widget %s is only available inside its chat", id)
	}
	if !widgets.ValidID(id) {
		return widgets.Widget{}, nil, fmt.Errorf("%q is not a valid widget ID", id)
	}
	widget, err := widgets.Get(scope.ProjectHex, root, id)
	if err != nil {
		return widgets.Widget{}, nil, fmt.Errorf("widget %s does not exist in this chat", id)
	}
	if widget.Type != widgets.TypeGallery && widget.Type != widgets.TypeVideo && widget.Type != widgets.TypeHTML {
		return widget, nil, fmt.Errorf("widget %s has unsupported type %s", id, widget.Type)
	}
	contents := make([][]byte, 0, len(widget.Items))
	for _, item := range widget.Items {
		data, err := widgets.ReadItem(scope.ProjectHex, root, item)
		if err != nil {
			return widget, nil, fmt.Errorf("widget %s is no longer valid: %v; it must be created again", id, err)
		}
		contents = append(contents, data)
	}
	return widget, contents, nil
}

// ItemPath is the stored file of a widget item, to open in another application.
func ItemPath(scope WidgetScope, widget widgets.Widget, index int) (string, error) {
	return widgets.ItemPath(scope.ProjectHex, scope.root(), widget.Items[index])
}

// DecodeItem decodes one widget image for preview.
func DecodeItem(data []byte) (image.Image, error) {
	return imagepreview.Decode(bytes.NewReader(data))
}

// WriteWidget prints a widget header, a strip of thumbnails that fits the
// terminal width (the last slot becomes "+N" on overflow) and a browse hint.
func WriteWidget(ctx context.Context, w io.Writer, term io.Writer, scope WidgetScope, id string) {
	widget, contents, err := LoadWidget(scope, id)
	if err != nil {
		fmt.Fprintf(w, "%s⚠ %s\n", stripIndent, safe(err.Error()))
		return
	}
	fmt.Fprintf(w, "%s%s\n", stripIndent, safe(WidgetHeader(widget)))
	if widget.Type != widgets.TypeGallery {
		label := "Open in a browser"
		if widget.Type == widgets.TypeVideo {
			label = "Open in a player"
		}
		for index := range widget.Items {
			if path, err := ItemPath(scope, widget, index); err == nil {
				fmt.Fprintf(w, "%s%s: %s\n", stripIndent, label, safe(path))
			}
		}
		return
	}
	if enabled(term) {
		opts := Options(term)
		writeStrip(ctx, w, contents, opts, stripWidth(term))
	} else {
		for _, item := range widget.Items {
			fmt.Fprintf(w, "%s  Image: %s\n", stripIndent, safe(item.Name))
		}
	}
	fmt.Fprintf(w, "%s/widget %s to browse with ← →\n", stripIndent, widget.ID)
}

// WidgetHeader is the one-line summary shown above a widget.
func WidgetHeader(widget widgets.Widget) string {
	parts := []string{"▣"}
	if widget.Title != "" {
		parts = append(parts, widget.Title, "·")
	}
	switch {
	case widget.Type == widgets.TypeHTML:
		parts = append(parts, "HTML page")
	default:
		noun := "image"
		if widget.Type == widgets.TypeVideo {
			noun = "video"
		}
		if len(widget.Items) != 1 {
			noun += "s"
		}
		parts = append(parts, fmt.Sprintf("%d %s", len(widget.Items), noun))
	}
	if !widget.CreatedAt.IsZero() {
		parts = append(parts, "·", widget.CreatedAt.Local().Format("2 Jan 15:04"))
	}
	return strings.Join(parts, " ")
}

func stripWidth(term io.Writer) int {
	return Options(term).Width + 2
}

// StripCapacity is how many thumbnail slots fit in width columns.
func StripCapacity(width int) int {
	usable := width - len(stripIndent)
	return max(1, (usable+thumbGap)/(thumbWidth+thumbGap))
}

func writeStrip(ctx context.Context, w io.Writer, contents [][]byte, opts imagepreview.Options, width int) {
	capacity := StripCapacity(width)
	shown := len(contents)
	if shown > capacity {
		shown = capacity - 1
	}
	opts.Width, opts.Height = thumbWidth, thumbHeight
	tiles := make([][]string, 0, shown+1)
	for _, data := range contents[:shown] {
		tiles = append(tiles, thumbnail(ctx, data, opts))
	}
	if hidden := len(contents) - shown; hidden > 0 {
		tiles = append(tiles, moreTile(hidden, opts.Colors))
	}
	for _, row := range JoinTiles(tiles) {
		fmt.Fprintf(w, "%s%s\n", stripIndent, row)
	}
}

func thumbnail(ctx context.Context, data []byte, opts imagepreview.Options) []string {
	img, err := DecodeItem(data)
	if err != nil {
		return moreTile(0, opts.Colors)
	}
	var rows []string
	err = imagepreview.Render(ctx, coverSquare(img), opts, func(row string) error {
		rows = append(rows, row)
		return nil
	})
	if err != nil {
		return moreTile(0, opts.Colors)
	}
	return rows
}

// coverSquare crops the centered square so every thumbnail fills its slot.
func coverSquare(img image.Image) image.Image {
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	x, y := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	return croppedImage{Image: img, rect: image.Rect(x, y, x+side, y+side)}
}

type croppedImage struct {
	image.Image
	rect image.Rectangle
}

func (c croppedImage) Bounds() image.Rectangle { return c.rect }

// JoinTiles lays tiles side by side, each padded to the thumbnail box.
func JoinTiles(tiles [][]string) []string {
	out := make([]string, thumbHeight)
	gap := strings.Repeat(" ", thumbGap)
	for i, tile := range tiles {
		for y := range thumbHeight {
			cell := ""
			if y < len(tile) {
				cell = tile[y]
			}
			if i > 0 {
				out[y] += gap
			}
			out[y] += cell + strings.Repeat(" ", max(0, thumbWidth-VisibleWidth(cell)))
		}
	}
	for y := range out {
		out[y] = strings.TrimRight(out[y], " ")
	}
	return out
}

// moreTile draws the dark "+N" slot; hidden 0 draws an empty placeholder.
func moreTile(hidden int, colors imagepreview.Colors) []string {
	label := ""
	if hidden > 0 {
		label = fmt.Sprintf("+%d", hidden)
	}
	rows := make([]string, thumbHeight)
	for y := range rows {
		text := strings.Repeat(" ", thumbWidth)
		if y == thumbHeight/2-1 && label != "" {
			left := (thumbWidth - len(label)) / 2
			text = strings.Repeat(" ", left) + label + strings.Repeat(" ", thumbWidth-left-len(label))
		}
		switch colors {
		case imagepreview.TrueColor:
			rows[y] = "\x1b[1;38;2;232;229;223;48;2;7;17;29m" + text + "\x1b[0m"
		case imagepreview.ANSI256:
			rows[y] = "\x1b[1;38;5;254;48;5;233m" + text + "\x1b[0m"
		default:
			rows[y] = boxRow(y, text)
		}
	}
	return rows
}

func boxRow(y int, text string) string {
	inner := thumbWidth - 2
	switch y {
	case 0:
		return "┌" + strings.Repeat("─", inner) + "┐"
	case thumbHeight - 1:
		return "└" + strings.Repeat("─", inner) + "┘"
	default:
		return "│" + text[1:thumbWidth-1] + "│"
	}
}

// VisibleWidth counts terminal columns, skipping ANSI CSI sequences.
func VisibleWidth(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			i = j + 1
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
		n++
	}
	return n
}
