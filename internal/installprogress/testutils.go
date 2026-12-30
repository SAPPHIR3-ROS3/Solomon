package installprogress

import (
	"io"
	"time"

	"github.com/muesli/termenv"
)

func NewForTest(out io.Writer, options Options, profile termenv.Profile, columns, rows int, now func() time.Time) *View {
	look := newStyle(out, profile)
	look.glyphs = unicodeGlyphs
	return newView(out, options, look, func() (int, int) { return columns, rows }, now)
}

func (v *View) DrawForTest() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.draw()
}
