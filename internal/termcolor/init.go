package termcolor

import (
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"golang.org/x/term"
)

var (
	initMu        sync.Mutex
	colorOn       atomic.Bool
	replRawStdout bool
)

func SetREPLRawStdout(v bool) {
	initMu.Lock()
	replRawStdout = v
	initMu.Unlock()
}

func REPLRawStdout() bool {
	initMu.Lock()
	defer initMu.Unlock()
	return replRawStdout
}

type InitOptions struct {
	Out        io.Writer
	NoColor    bool
	ForceColor bool
}

func Init(opts InitOptions) {
	initMu.Lock()
	defer initMu.Unlock()
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}
	enabled := colorsEnabled(out, opts.NoColor, opts.ForceColor)
	colorOn.Store(enabled)
	r := lipgloss.NewRenderer(out)
	if !enabled {
		r.SetColorProfile(termenv.Ascii)
	} else {
		r.SetColorProfile(termenv.ANSI256)
	}
	lipgloss.SetDefaultRenderer(r)
	rebuildTheme()
}

func Enabled() bool {
	return colorOn.Load()
}

func Plain(s string) string {
	start := strings.IndexByte(s, '\x1b')
	if start < 0 {
		return s
	}
	var out strings.Builder
	out.Grow(len(s))
	for start >= 0 {
		end := sgrEnd(s[start:])
		if end == 0 {
			end = 1
			out.WriteString(s[:start+1])
		} else {
			out.WriteString(s[:start])
		}
		s = s[start+end:]
		start = strings.IndexByte(s, '\x1b')
	}
	out.WriteString(s)
	return out.String()
}

func sgrEnd(s string) int {
	if len(s) < 3 || s[1] != '[' {
		return 0
	}
	for i := 2; i < len(s); i++ {
		if s[i] == 'm' {
			return i + 1
		}
		if s[i] < '0' || s[i] > ';' {
			return 0
		}
	}
	return 0
}

func colorsEnabled(w io.Writer, explicitNoColor, forceColor bool) bool {
	if explicitNoColor {
		return false
	}
	if forceColor {
		return true
	}
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if os.Getenv("CLICOLOR") == "0" {
		return false
	}
	if !writerIsTerminal(w) {
		return false
	}
	return true
}

func writerIsTerminal(w io.Writer) bool {
	type fdWriter interface {
		Fd() uintptr
	}
	f, ok := w.(fdWriter)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

func profile() termenv.Profile {
	initMu.Lock()
	defer initMu.Unlock()
	if !colorOn.Load() {
		return termenv.Ascii
	}
	return lipgloss.DefaultRenderer().ColorProfile()
}

func renderThemeStyle(style *ink, s string) string {
	initMu.Lock()
	defer initMu.Unlock()
	if !colorOn.Load() {
		return s
	}
	return style.Render(s)
}

func colorEnabled() bool {
	return colorOn.Load()
}
