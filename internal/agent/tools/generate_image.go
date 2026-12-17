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
)

const generateImageDescription = "Generate one image from a prompt, optionally editing or guided by local reference images. Uses the default image model chosen in the model picker's Image tab (or, when unset, the first available image model, preferring the chat model's provider) unless provider/model are given; call listImageModels to see alternatives. Saves to images/ in the project unless outputPath is set (a folder, or a file path that must not exist). Optional aspectRatio (one of 1:1, 16:9, 9:16, 4:3, 3:4, 3:2, 2:3, 21:9, 9:21, 2:1, 1:2, 5:4, 4:5; omit to let the provider decide; some providers only approximate it, compare the returned width and height) and quality (low, medium, high, auto). The image is previewed in the tool call; to show images inside your reply, pass their paths to createWidget. ImageRequest fields: Prompt, Provider, Model, References []string, OutputPath, AspectRatio, Quality. ImageResult fields: Path, Provider, Model, SizeBytes, Width, Height."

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
	target, exact, err := imageOutputTarget(env, args.OutputPath)
	if err != nil {
		return nil, err
	}
	if err := currentProtectedConfig().check(target, true); err != nil {
		return nil, err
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
		model = image.Model
	}
	return WithFileChangeTrackingPaths(ctx, env, []string{target}, func() (any, error) {
		path := target
		stageBeforeEdit(env, target)
		if exact {
			if err := imagegen.WriteNew(path, data); err != nil {
				return nil, fmt.Errorf("generateImage: %w", err)
			}
		} else {
			saved, err := imagegen.Save(target, args.Prompt, data, time.Now())
			if err != nil {
				return nil, fmt.Errorf("generateImage: %w", err)
			}
			path = saved
		}
		stageAfterEdit(env, "create", path, "")
		stageProjectPath(env, path)
		mime := http.DetectContentType(data)
		attachment := images.Attachment{Path: path, MediaType: "image", PresentationOnly: true, Generated: true, MIMEType: mime, Data: data}
		result := map[string]any{
			"path":                    displayPath(env, path),
			"provider":                provider.Name,
			"model":                   model,
			"size_bytes":              len(data),
			"content":                 fmt.Sprintf("Image generated with %s (%s) and saved to %s. It is shown to the user; use readFile to inspect it.", model, provider.Name, displayPath(env, path)),
			images.ToolAttachmentsKey: []images.Attachment{attachment},
		}
		if width, height, ok := imagegen.Dimensions(data); ok {
			result["width"], result["height"] = width, height
		}
		if !aspect.IsZero() {
			result["requested_aspect_ratio"] = aspect.String()
		}
		return result, nil
	})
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
		} else if entry, ok := firstImageModel(availableImageModels(ctx, cfg), providerName); ok {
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

func imageOutputTarget(env *Env, output string) (string, bool, error) {
	output = strings.TrimSpace(output)
	if output == "" {
		output = imagegen.Dir
	}
	path, err := jailedPath(env, output)
	if err != nil {
		return "", false, err
	}
	exact := filepath.Ext(path) != "" && !strings.HasSuffix(output, "/")
	return path, exact, nil
}

func displayPath(env *Env, path string) string {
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
