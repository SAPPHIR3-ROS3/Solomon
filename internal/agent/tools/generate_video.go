package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/videogen"
)

const generateVideoDescription = "Generate one video from a prompt, optionally starting from images. Uses the default video model chosen in the model picker's Video tab unless provider/model are given; without a default, call listVideoModels and pass one. Videos are billed by the provider, usually per second and far more than images: generate one only when the user asks for it, keep it as short as the task allows and never retry a paid job by submitting it again. " +
	"The call waits until the video is ready, often several minutes. If waiting stops early the error names the job: call again with Job, Provider and Model to collect it without paying twice. The video is kept in this conversation and Path is a chat:// path that createWidget and exportMedia understand; it is shown in the tool call. " +
	"Optional FirstFrame, LastFrame and References are image paths (chat:// or local); AspectRatio such as 16:9; Seconds; Resolution such as 720p; Audio true or false, only where the model has the choice. Accepted values depend on the model, see listVideoModels. VideoRequest fields: Prompt, Provider, Model, FirstFrame, LastFrame, References []string, AspectRatio, Seconds int, Resolution, Audio *bool, Job. VideoResult fields: Path, Provider, Model, Job, MIME, SizeBytes, CostUSD."

type generateVideoArgs struct {
	Prompt      string   `json:"prompt"`
	Provider    string   `json:"provider"`
	Model       string   `json:"model"`
	FirstFrame  string   `json:"firstFrame"`
	LastFrame   string   `json:"lastFrame"`
	References  []string `json:"references"`
	AspectRatio string   `json:"aspectRatio"`
	Seconds     int      `json:"seconds"`
	Resolution  string   `json:"resolution"`
	Audio       *bool    `json:"audio"`
	Job         string   `json:"job"`
}

func execGenerateVideo(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	var args generateVideoArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	result, err := generateVideo(ctx, env, args)
	if err != nil {
		return nil, fmt.Errorf("generateVideo: %w", err)
	}
	return result, nil
}

func generateVideo(ctx context.Context, env *Env, args generateVideoArgs) (any, error) {
	args.Prompt = strings.TrimSpace(args.Prompt)
	args.Job = strings.TrimSpace(args.Job)
	if args.Prompt == "" && args.Job == "" {
		return nil, errors.New("prompt is required")
	}
	if args.Seconds < 0 {
		return nil, errors.New("seconds must be positive")
	}
	if _, err := chatMediaDir(env); err != nil {
		return nil, err
	}
	cfg := latestConfig(env)
	provider, model, err := videoModelChoice(cfg, args.Provider, args.Model)
	if err != nil {
		return nil, err
	}
	request, err := videoRequest(env, args, model)
	if err != nil {
		return nil, err
	}
	generator, err := llm.NewVideoGenerator(ctx, cfg, provider)
	if err != nil {
		return nil, err
	}
	var video videogen.Video
	if args.Job != "" {
		video, err = generator.Resume(ctx, args.Job, model)
	} else {
		video, err = generator.Generate(ctx, request)
	}
	if err != nil {
		return nil, err
	}
	return saveVideo(env, args, provider.Name, video)
}

func saveVideo(env *Env, args generateVideoArgs, provider string, video videogen.Video) (any, error) {
	dir, err := chatMediaDir(env)
	if err != nil {
		return nil, err
	}
	name := "video"
	if args.Prompt != "" {
		name = imagegen.Slug(args.Prompt)
	}
	name = time.Now().Format("20060102-150405") + "-" + name + videogen.Extension(video.MIME)
	saved, err := writeNumbered(filepath.Join(dir, name), video.Data)
	if err != nil {
		return nil, fmt.Errorf("%w; the video is ready, so call again with job %q instead of submitting a new one", err, video.JobID)
	}
	path := displayPath(env, saved)
	result := map[string]any{
		"path":       path,
		"provider":   provider,
		"model":      video.Model,
		"job":        video.JobID,
		"mime":       video.MIME,
		"size_bytes": len(video.Data),
		"content":    fmt.Sprintf("Video generated with %s (%s) and kept in this conversation as %s. It is shown to the user in this tool call; use createWidget to show it inside your reply and exportMedia to save it elsewhere.", video.Model, provider, path),
		images.ToolAttachmentsKey: []images.Attachment{{
			Path: path, MediaType: "video", PresentationOnly: true, Generated: true, MIMEType: video.MIME,
		}},
	}
	if video.Cost > 0 {
		result["cost_usd"] = video.Cost
	}
	return result, nil
}

func videoRequest(env *Env, args generateVideoArgs, model string) (videogen.Request, error) {
	aspect, err := imagegen.ParseAspect(args.AspectRatio)
	if err != nil {
		return videogen.Request{}, err
	}
	request := videogen.Request{
		Model: model, Prompt: args.Prompt, Aspect: aspect, Seconds: args.Seconds,
		Resolution: strings.TrimSpace(args.Resolution), Audio: args.Audio,
	}
	if request.FirstFrame, err = videoFrame(env, args.FirstFrame); err != nil {
		return request, err
	}
	if request.LastFrame, err = videoFrame(env, args.LastFrame); err != nil {
		return request, err
	}
	for _, path := range args.References {
		reference, err := videoFrame(env, path)
		if err != nil {
			return request, err
		}
		if reference == nil {
			return request, errors.New("reference paths must not be empty")
		}
		request.References = append(request.References, *reference)
	}
	return request, nil
}

func videoFrame(env *Env, path string) (*imagegen.Reference, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	source, err := jailedPath(env, path)
	if err != nil {
		return nil, err
	}
	image, err := imagegen.LoadReference(source)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(image.MIME, "image/") {
		return nil, fmt.Errorf("%s is not an image", path)
	}
	return &image, nil
}

func videoModelChoice(cfg *config.Root, providerName, model string) (*config.Provider, string, error) {
	if cfg == nil {
		return nil, "", errors.New("configuration is not loaded")
	}
	providerName, model = strings.TrimSpace(providerName), strings.TrimSpace(model)
	if model == "" && (providerName == "" || providerName == cfg.VideoModel.Provider) {
		providerName, model = cfg.VideoModel.Provider, cfg.VideoModel.Model
	}
	if model == "" {
		return nil, "", errors.New("no default video model: pass provider and model from listVideoModels, or ask the user to choose one in the model picker's Video tab")
	}
	if providerName == "" {
		providerName = cfg.VideoModel.Provider
	}
	if providerName == "" {
		return nil, "", errors.New("provider is required with model; see listVideoModels")
	}
	provider := config.ProviderByName(cfg, providerName)
	if provider == nil {
		return nil, "", fmt.Errorf("unknown provider %q; see listVideoModels", providerName)
	}
	return provider, model, nil
}
