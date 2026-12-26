package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/video"
)

const readVideoDescription = "Read a local MP4, MOV, WebM, or MKV video (H.264, HEVC, VP8, VP9, or AV1) and attach contact sheets of time-labelled frames, chosen regularly and at sudden sounds and scene changes. Optional start and end in seconds limit the range for closer frames; 0 and 0 cover the whole video. For the words spoken in it use transcribeVideo. Accepts project-relative or absolute paths."

const transcribeVideoDescription = "Transcribe the speech in a local MP4, MOV, WebM, or MKV video (AAC or Opus audio) on this computer, in any language, with the time of each sentence. Optional start and end in seconds limit the range; 0 and 0 cover the whole video, up to 30 minutes per call. It takes a few seconds per minute of audio, more on a weak computer. The first use downloads a 60 MB speech model. Accepts project-relative or absolute paths."

type videoRange struct {
	path       string
	start, end time.Duration
}

func parseVideoRange(env *Env, tool string, raw json.RawMessage) (videoRange, error) {
	var args struct {
		Path  string  `json:"path"`
		Start float64 `json:"start"`
		End   float64 `json:"end"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return videoRange{}, err
	}
	if strings.TrimSpace(args.Path) == "" {
		return videoRange{}, fmt.Errorf("%s: video path is required", tool)
	}
	const longest = 7 * 24 * 60 * 60
	if args.Start < 0 || args.End < 0 || args.Start > longest || args.End > longest || (args.End > 0 && args.End <= args.Start) {
		return videoRange{}, fmt.Errorf("%s: start and end must be seconds, with end after start", tool)
	}
	path, err := jailedPath(env, args.Path)
	if err != nil {
		return videoRange{}, err
	}
	if env.ActivateInstructionsFromAbsPath != nil {
		env.ActivateInstructionsFromAbsPath(path)
	}
	return videoRange{path, videoSeconds(args.Start), videoSeconds(args.End)}, nil
}

func execTranscribeVideo(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	args, err := parseVideoRange(env, "transcribeVideo", raw)
	if err != nil {
		return nil, err
	}
	transcript, err := video.Transcribe(ctx, args.path, args.start, args.end)
	if err != nil {
		return nil, fmt.Errorf("transcribeVideo: %w", err)
	}
	return map[string]any{"path": args.path, "language": transcript.Language, "content": transcript.Describe()}, nil
}

func execReadVideo(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	args, err := parseVideoRange(env, "readVideo", raw)
	if err != nil {
		return nil, err
	}
	path := args.path
	board, err := video.Build(ctx, path, args.start, args.end)
	if err != nil {
		return nil, fmt.Errorf("readVideo: %w", err)
	}
	attachments := make([]images.Attachment, 0, len(board.Sheets))
	for i, sheet := range board.Sheets {
		attachments = append(attachments, images.Attachment{Path: fmt.Sprintf("%s#sheet=%d", path, i+1), MIMEType: "image/jpeg", Data: sheet})
	}
	mime, _ := video.FileMIME(path)
	return map[string]any{
		"path": path, "type": "video", "mime_type": mime,
		"width": board.Info.Width, "height": board.Info.Height,
		"duration_seconds":        board.Info.Duration.Seconds(),
		"content":                 board.Describe() + " Requires a vision-capable model.",
		images.ToolAttachmentsKey: attachments,
	}, nil
}

func videoSeconds(value float64) time.Duration {
	return time.Duration(value * float64(time.Second))
}
