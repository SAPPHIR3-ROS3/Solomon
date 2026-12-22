package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagepreview"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
)

const cropImageDescription = "Crop an image (a local file or a chat:// path) to an aspect ratio (any W:H, e.g. 16:9); the source is never modified. Optional center [x, y] as fractions of the source width and height (default [0.5, 0.5], the source center); the window is shifted to stay inside the image. Optional width in pixels (default the largest that fits); height follows from the ratio. The result is kept in this conversation, not in the project, as chat://<name>-<W>x<H>; use exportMedia only when the user or the task needs the file elsewhere. The result is previewed in the tool call; to show it inside your reply, use createWidget. CropRequest fields: Path, AspectRatio, Center []float64, Width. CropResult fields: Path, Width, Height, X, Y, SourceWidth, SourceHeight."

type cropImageArgs struct {
	Path        string    `json:"path"`
	AspectRatio string    `json:"aspectRatio"`
	Center      []float64 `json:"center"`
	Width       int       `json:"width"`
	OutputPath  string    `json:"outputPath"`
}

func execCropImage(_ context.Context, env *Env, raw json.RawMessage) (any, error) {
	var args cropImageArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(args.Path) == "" {
		return nil, fmt.Errorf("cropImage: path is required")
	}
	aspect, err := imagegen.ParseRatio(args.AspectRatio)
	if err != nil {
		return nil, fmt.Errorf("cropImage: %w", err)
	}
	if args.OutputPath != "" {
		return nil, fmt.Errorf("cropImage: %w", errMediaOutputPath)
	}
	opts := imagegen.CropOptions{Aspect: aspect, CenterX: 0.5, CenterY: 0.5, Width: args.Width}
	switch len(args.Center) {
	case 0:
	case 2:
		opts.CenterX, opts.CenterY = args.Center[0], args.Center[1]
	default:
		return nil, fmt.Errorf("cropImage: center must be [x, y]")
	}
	source, err := jailedPath(env, args.Path)
	if err != nil {
		return nil, err
	}
	src, err := imagepreview.Open(source)
	if err != nil {
		return nil, fmt.Errorf("cropImage: %w", err)
	}
	rect, err := imagegen.CropRect(src.Bounds(), opts)
	if err != nil {
		return nil, fmt.Errorf("cropImage: %w", err)
	}
	dir, err := chatMediaDir(env)
	if err != nil {
		return nil, fmt.Errorf("cropImage: %w", err)
	}
	output := filepath.Join(dir, cropName(source, aspect))
	data, err := imagegen.Encode(imagegen.Crop(src, rect), output)
	if err != nil {
		return nil, fmt.Errorf("cropImage: %w", err)
	}
	saved, err := writeNumbered(output, data)
	if err != nil {
		return nil, fmt.Errorf("cropImage: %w", err)
	}
	path := displayPath(env, saved)
	origin := rect.Min.Sub(src.Bounds().Min)
	return map[string]any{
		"path":                    path,
		"width":                   rect.Dx(),
		"height":                  rect.Dy(),
		"x":                       origin.X,
		"y":                       origin.Y,
		"source_width":            src.Bounds().Dx(),
		"source_height":           src.Bounds().Dy(),
		"content":                 fmt.Sprintf("Cropped %s to %s (%dx%d at %d,%d) and kept in this conversation as %s. It is shown to the user; use exportMedia to save it elsewhere.", displayPath(env, source), aspect, rect.Dx(), rect.Dy(), origin.X, origin.Y, path),
		images.ToolAttachmentsKey: []images.Attachment{generatedAttachment(saved, data)},
	}, nil
}

func cropName(source string, aspect imagegen.Aspect) string {
	ext := strings.ToLower(filepath.Ext(source))
	if ext != ".jpg" && ext != ".jpeg" {
		ext = ".png"
	}
	base := strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
	return fmt.Sprintf("%s-%dx%d%s", base, aspect.W, aspect.H, ext)
}
