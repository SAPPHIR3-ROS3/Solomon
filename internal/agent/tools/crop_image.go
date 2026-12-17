package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagepreview"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
)

const cropImageDescription = "Crop a local image to an aspect ratio (any W:H, e.g. 16:9) and save it as a new file; the source is never modified. Optional center [x, y] as fractions of the source width and height (default [0.5, 0.5], the source center); the window is shifted to stay inside the image. Optional width in pixels (default the largest that fits); height follows from the ratio. Saves next to the source as <name>-<W>x<H> unless outputPath (.png, .jpg or .jpeg, must not exist) is set. The result is previewed in the tool call; to show it inside your reply, use createWidget. CropRequest fields: Path, AspectRatio, Center []float64, Width, OutputPath. CropResult fields: Path, Width, Height, X, Y, SourceWidth, SourceHeight."

const maxCropNameAttempts = 100

type cropImageArgs struct {
	Path        string    `json:"path"`
	AspectRatio string    `json:"aspectRatio"`
	Center      []float64 `json:"center"`
	Width       int       `json:"width"`
	OutputPath  string    `json:"outputPath"`
}

func execCropImage(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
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
	output, exact, err := cropOutputTarget(env, source, aspect, args.OutputPath)
	if err != nil {
		return nil, err
	}
	if err := currentProtectedConfig().check(output, true); err != nil {
		return nil, err
	}
	data, err := imagegen.Encode(imagegen.Crop(src, rect), output)
	if err != nil {
		return nil, fmt.Errorf("cropImage: %w", err)
	}
	return WithFileChangeTrackingPaths(ctx, env, []string{output}, func() (any, error) {
		stageBeforeEdit(env, output)
		path, err := writeCrop(output, exact, data)
		if err != nil {
			return nil, fmt.Errorf("cropImage: %w", err)
		}
		stageAfterEdit(env, "create", path, "")
		stageProjectPath(env, path)
		origin := rect.Min.Sub(src.Bounds().Min)
		attachment := images.Attachment{Path: path, MediaType: "image", PresentationOnly: true, Generated: true, MIMEType: http.DetectContentType(data), Data: data}
		return map[string]any{
			"path":                    displayPath(env, path),
			"width":                   rect.Dx(),
			"height":                  rect.Dy(),
			"x":                       origin.X,
			"y":                       origin.Y,
			"source_width":            src.Bounds().Dx(),
			"source_height":           src.Bounds().Dy(),
			"content":                 fmt.Sprintf("Cropped %s to %s (%dx%d at %d,%d) and saved to %s. It is shown to the user.", displayPath(env, source), aspect, rect.Dx(), rect.Dy(), origin.X, origin.Y, displayPath(env, path)),
			images.ToolAttachmentsKey: []images.Attachment{attachment},
		}, nil
	})
}

func cropOutputTarget(env *Env, source string, aspect imagegen.Aspect, output string) (string, bool, error) {
	output = strings.TrimSpace(output)
	if output != "" {
		path, err := jailedPath(env, output)
		if err != nil {
			return "", false, err
		}
		if filepath.Ext(path) != "" && !strings.HasSuffix(output, "/") {
			return path, true, nil
		}
		return filepath.Join(path, cropName(source, aspect)), false, nil
	}
	return filepath.Join(filepath.Dir(source), cropName(source, aspect)), false, nil
}

func cropName(source string, aspect imagegen.Aspect) string {
	ext := strings.ToLower(filepath.Ext(source))
	if ext != ".jpg" && ext != ".jpeg" {
		ext = ".png"
	}
	base := strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
	return fmt.Sprintf("%s-%dx%d%s", base, aspect.W, aspect.H, ext)
}

func writeCrop(path string, exact bool, data []byte) (string, error) {
	if exact {
		return path, imagegen.WriteNew(path, data)
	}
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for attempt := 1; attempt <= maxCropNameAttempts; attempt++ {
		candidate := path
		if attempt > 1 {
			candidate = fmt.Sprintf("%s-%d%s", base, attempt, ext)
		}
		err := imagegen.WriteNew(candidate, data)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return candidate, err
	}
	return "", fmt.Errorf("no free file name for %s", filepath.Base(path))
}
