package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

const generateImageDescription = "Generate one image from a prompt, optionally editing or guided by local reference images. Uses the default image model chosen in the model picker's Image tab (or, when unset, the first available image model, preferring the chat model's provider) unless provider/model are given; call listImageModels to see alternatives. The image is kept in this conversation, not in the project, and Path is a chat:// path that only readFile, copyFile, cropImage, createWidget, exportMedia and References understand. Use exportMedia only when the user or the task needs the file in the project or elsewhere. Optional aspectRatio (one of 1:1, 16:9, 9:16, 4:3, 3:4, 3:2, 2:3, 21:9, 9:21, 2:1, 1:2, 5:4, 4:5; omit to let the provider decide; some providers only approximate it, compare the returned width and height) and quality (low, medium, high, auto). The image is previewed in the tool call; to show images inside your reply, pass their paths to createWidget. ImageRequest fields: Prompt, Provider, Model, References []string, AspectRatio, Quality. ImageResult fields: Path, Provider, Model, SizeBytes, Width, Height."

type generateImageArgs struct {
	Prompt      string   `json:"prompt"`
	Provider    string   `json:"provider"`
	Model       string   `json:"model"`
	References  []string `json:"references"`
	OutputPath  string   `json:"outputPath"`
	AspectRatio string   `json:"aspectRatio"`
	Quality     string   `json:"quality"`
}

func execGenerateImage(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	var args generateImageArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	args.Prompt = strings.TrimSpace(args.Prompt)
	if args.Prompt == "" {
		return nil, fmt.Errorf("generateImage: prompt is required")
	}
	if args.OutputPath != "" {
		return nil, fmt.Errorf("generateImage: %w", errMediaOutputPath)
	}
	aspect, err := imagegen.ParseAspect(args.AspectRatio)
	if err != nil {
		return nil, fmt.Errorf("generateImage: %w", err)
	}
	cfg := latestConfig(env)
	provider, model, err := imageModelChoice(ctx, cfg, args.Provider, args.Model)
	if err != nil {
		return nil, err
	}
	refs := make([]imagegen.Reference, 0, len(args.References))
	for _, ref := range args.References {
		path, err := jailedPath(env, ref)
		if err != nil {
			return nil, err
		}
		loaded, err := imagegen.LoadReference(path)
		if err != nil {
			return nil, fmt.Errorf("generateImage: %w", err)
		}
		refs = append(refs, loaded)
	}
	if _, err := chatMediaDir(env); err != nil {
		return nil, fmt.Errorf("generateImage: %w", err)
	}
	generator, err := llm.NewImageGenerator(ctx, cfg, provider)
	if err != nil {
		return nil, fmt.Errorf("generateImage: %w", err)
	}
	image, err := generator.Generate(ctx, imagegen.Request{
		Model: model, Prompt: args.Prompt, References: refs,
		Aspect: aspect, Quality: strings.TrimSpace(args.Quality),
	})
	if err != nil {
		return nil, fmt.Errorf("generateImage: %w", err)
	}
	data := image.Data
	if image.Model != "" {
		if err := imagegen.RememberModel(model, image.Model); err != nil {
			logging.Diagnostic("could not remember the reported image model", map[string]any{"error": err.Error()})
		}
		model = image.Model
	}
	dir, err := chatMediaDir(env)
	if err != nil {
		return nil, fmt.Errorf("generateImage: %w", err)
	}
	saved, err := imagegen.Save(dir, args.Prompt, data, time.Now())
	if err != nil {
		return nil, fmt.Errorf("generateImage: %w", err)
	}
	path := displayPath(env, saved)
	result := map[string]any{
		"path":                    path,
		"provider":                provider.Name,
		"model":                   model,
		"size_bytes":              len(data),
		"content":                 fmt.Sprintf("Image generated with %s (%s) and kept in this conversation as %s. It is shown to the user; use readFile to inspect it and exportMedia to save it elsewhere.", model, provider.Name, path),
		images.ToolAttachmentsKey: []images.Attachment{generatedAttachment(saved, data)},
	}
	if width, height, ok := imagegen.Dimensions(data); ok {
		result["width"], result["height"] = width, height
	}
	if !aspect.IsZero() {
		result["requested_aspect_ratio"] = aspect.String()
	}
	return result, nil
}

func generatedAttachment(path string, data []byte) images.Attachment {
	return images.Attachment{Path: path, MediaType: "image", PresentationOnly: true, Generated: true, MIMEType: http.DetectContentType(data), Data: data}
}

func latestConfig(env *Env) *config.Root {
	if cfg, err := config.Load(); err == nil && cfg != nil {
		return cfg
	}
	if env != nil {
		return env.Cfg
	}
	return nil
}

func imageModelChoice(ctx context.Context, cfg *config.Root, providerName, model string) (*config.Provider, string, error) {
	if cfg == nil {
		return nil, "", fmt.Errorf("generateImage: configuration is not loaded")
	}
	providerName = strings.TrimSpace(providerName)
	model = strings.TrimSpace(model)
	if model == "" {
		if cfg.ImageModel.Model != "" && (providerName == "" || providerName == cfg.ImageModel.Provider) {
			providerName, model = cfg.ImageModel.Provider, cfg.ImageModel.Model
		} else if entry, ok := firstImageModel(availableMediaModels(ctx, cfg, "image", cfg.ImageModel), providerName); ok {
			providerName, model = entry.Provider, entry.Model
		} else {
			return nil, "", fmt.Errorf("generateImage: no image model available; ask the user to connect a provider with image models, or pass provider and model from listImageModels")
		}
	}
	if providerName == "" {
		providerName = cfg.ImageModel.Provider
	}
	if providerName == "" {
		providerName = cfg.Current.Provider
	}
	provider := config.ProviderByName(cfg, providerName)
	if provider == nil {
		return nil, "", fmt.Errorf("generateImage: unknown provider %q; see listImageModels", providerName)
	}
	return provider, model, nil
}

func displayPath(env *Env, path string) string {
	if dir, err := chatMediaDir(env); err == nil && filepath.Dir(path) == dir {
		return widgets.MediaScheme + filepath.Base(path)
	}
	if env == nil || env.ProjRoot == "" {
		return path
	}
	roots := []string{env.ProjRoot}
	if resolved, err := filepath.EvalSymlinks(env.ProjRoot); err == nil && resolved != env.ProjRoot {
		roots = append(roots, resolved)
	}
	for _, root := range roots {
		if rel, err := filepath.Rel(root, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel)
		}
	}
	return path
}
