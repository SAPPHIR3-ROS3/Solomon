package turnloop

import (
	"context"
	"io"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mediaartifact"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/terminalmedia"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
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

func showAssistantMedia(ctx context.Context, h Host, out io.Writer, message *chatstore.Message, root string) {
	prose := tooling.LegacyProseOutsideToolCalls(message.Content)
	message.MediaPreviews = mediaartifact.CaptureReferences(prose, root)
	references := mediaartifact.References(prose, root)
	if len(references) > 0 {
		message.MediaRoot = root
	}
	if h.MachineMode() {
		h.PresentMedia(message.MediaPreviews, references)
		return
	}
	seen := terminalmedia.WriteAttachments(ctx, out, message.MediaPreviews)
	if terminalmedia.PreviewsEnabled(out) {
		terminalmedia.WriteDescriptors(ctx, out, references, seen)
	}
}
