package video

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"time"

	scale "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

const (
	landscapeEdge = 512
	portraitEdge  = 640
	sheetGap      = 6
	sheetQuality  = 82
	labelScale    = 2
)

type Frame struct {
	At     time.Duration `json:"at"`
	Reason Reason        `json:"reason"`
	image  *image.RGBA
}

type grid struct {
	columns, rows, edge int
}

func sheetGrid(info Info) grid {
	if info.Height > info.Width {
		return grid{columns: 4, rows: 2, edge: portraitEdge}
	}
	return grid{columns: 3, rows: 3, edge: landscapeEdge}
}

func (g grid) cells() int { return g.columns * g.rows }

func drawSheets(frames []Frame, layout grid) ([][]byte, error) {
	var sheets [][]byte
	for start := 0; start < len(frames); start += layout.cells() {
		data, err := drawSheet(frames[start:min(len(frames), start+layout.cells())], layout)
		if err != nil {
			return nil, err
		}
		sheets = append(sheets, data)
	}
	return sheets, nil
}

func drawSheet(frames []Frame, layout grid) ([]byte, error) {
	cell := frames[0].image.Bounds().Size()
	columns := min(layout.columns, len(frames))
	rows := (len(frames) + columns - 1) / columns
	sheet := image.NewRGBA(image.Rect(0, 0, columns*(cell.X+sheetGap)-sheetGap, rows*(cell.Y+sheetGap)-sheetGap))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	for i, f := range frames {
		origin := image.Pt(i%columns*(cell.X+sheetGap), i/columns*(cell.Y+sheetGap))
		draw.Draw(sheet, image.Rectangle{Min: origin, Max: origin.Add(cell)}, f.image, image.Point{}, draw.Src)
		drawLabel(sheet, origin, Clock(f.At))
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, sheet, &jpeg.Options{Quality: sheetQuality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func drawLabel(sheet *image.RGBA, origin image.Point, text string) {
	face := basicfont.Face7x13
	size := image.Rect(0, 0, len(text)*face.Advance+4, face.Height+2)
	label := image.NewRGBA(size)
	draw.Draw(label, size, image.NewUniform(color.Black), image.Point{}, draw.Src)
	writer := font.Drawer{Dst: label, Src: image.NewUniform(color.White), Face: face, Dot: fixed.P(2, face.Ascent+1)}
	writer.DrawString(text)
	target := image.Rectangle{Min: origin, Max: origin.Add(size.Size().Mul(labelScale))}
	scale.NearestNeighbor.Scale(sheet, target, label, size, draw.Src, nil)
}

func Clock(at time.Duration) string {
	tenths := int64(at.Round(100*time.Millisecond) / (100 * time.Millisecond))
	seconds := tenths / 10
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d.%d", seconds/3600, seconds/60%60, seconds%60, tenths%10)
	}
	return fmt.Sprintf("%d:%02d.%d", seconds/60, seconds%60, tenths%10)
}
