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
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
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
	if widget.Type == widgets.TypeHTML {
		path, err := terminalmedia.ItemPath(r.widgetScope(), widget, 0)
		if err != nil {
			return err
		}
		return fmt.Errorf("widget %s is an HTML page: open %s in a browser", id, path)
	}
	if widget.Type == widgets.TypeVideo {
		if start < 1 || start > len(widget.Items) {
			return fmt.Errorf("widget %s has %d item(s)", id, len(widget.Items))
		}
		path, err := terminalmedia.ItemPath(r.widgetScope(), widget, start-1)
		if err != nil {
			return err
		}
		return fmt.Errorf("widget %s is a video: open %s in a player", id, path)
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
