package agentruntime

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/multiline"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/repl/editor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/terminalmedia"
	"golang.org/x/term"
)

func (r *Runtime) widgetScope() terminalmedia.WidgetScope {
	return terminalmedia.WidgetScope{ProjectHex: r.ProjHex, ChatID: r.currentSessionID()}
}

// browseWidget opens a fullscreen carousel over a widget's items.
func (r *Runtime) browseWidget(ctx context.Context, out io.Writer, id string, start int) error {
	widget, contents, err := terminalmedia.LoadWidget(r.widgetScope(), id)
	if err != nil {
		return err
	}
	if !terminalmedia.IsTerminal(out) || !term.IsTerminal(int(os.Stdin.Fd())) {
		return fmt.Errorf("/widget needs an interactive terminal")
	}
	if start < 1 || start > len(contents) {
		return fmt.Errorf("widget %s has %d item(s)", id, len(contents))
	}
	restore, err := multiline.EnterRawStdin()
	if err != nil {
		return err
	}
	defer restore()
	_, _ = io.WriteString(out, terminalmedia.EnterFullscreen)
	defer io.WriteString(out, terminalmedia.LeaveFullscreen)
	reader := bufio.NewReader(os.Stdin)
	index := start - 1
	for {
		terminalmedia.WriteSlide(ctx, out, widget, contents, index)
		key, err := editor.ReadKey(reader)
		if err != nil {
			return nil
		}
		step, done := terminalmedia.CarouselStep(key.Rune, key.Seq)
		if done || ctx.Err() != nil {
			return nil
		}
		index = (index + step + len(contents)) % len(contents)
	}
}
