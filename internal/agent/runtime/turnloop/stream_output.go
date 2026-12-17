package turnloop

import (
	"context"
	"io"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/terminalmedia"
)

func streamOutput(ctx context.Context, h Host, out io.Writer) (io.Writer, func()) {
	if h.MachineMode() {
		return io.Discard, func() {}
	}
	if terminalmedia.PreviewsEnabled(out) {
		widgets := terminalmedia.NewWidgetWriter(ctx, termcolor.NewErrorLineWriter(out), out, h.WidgetScope())
		return widgets, func() { _ = widgets.Close() }
	}
	return termcolor.NewErrorLineWriter(out), func() {}
}
