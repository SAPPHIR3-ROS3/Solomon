package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/videogen"
)

const listVideoModelsDescription = "List video generation models available from the configured providers, marking the default chosen in the model picker's Video tab, if any. OpenRouter models also carry their accepted aspect ratios, seconds, resolutions and frames, and their prices in US dollars per unit named by the key (for example per second of video). Pass a listed provider and model to generateVideo. VideoModels fields: Models []VideoModel{Provider, Model, Default, AspectRatios, Seconds, Resolutions, Frames, Audio, Requires, Pricing map[string]string}, Count, Default *VideoModel."

type videoModelEntry struct {
	mediaModelEntry
	AspectRatios []string          `json:"aspect_ratios,omitempty"`
	Seconds      string            `json:"seconds,omitempty"`
	Resolutions  []string          `json:"resolutions,omitempty"`
	Frames       []string          `json:"frames,omitempty"`
	Audio        bool              `json:"audio,omitempty"`
	Requires     []string          `json:"requires,omitempty"`
	Pricing      map[string]string `json:"pricing,omitempty"`
}

func execListVideoModels(ctx context.Context, env *Env, _ json.RawMessage) (any, error) {
	cfg := latestConfig(env)
	if cfg == nil {
		return nil, fmt.Errorf("listVideoModels: configuration is not loaded")
	}
	specs := map[string]map[string]videogen.Spec{}
	models := []videoModelEntry{}
	for _, found := range availableMediaModels(ctx, cfg, "video", cfg.VideoModel) {
		if _, loaded := specs[found.Provider]; !loaded {
			specs[found.Provider] = videoSpecs(ctx, cfg, found.Provider)
		}
		spec, known := specs[found.Provider][found.Model]
		if known && !spec.Usable() {
			continue
		}
		models = append(models, videoModelEntry{
			mediaModelEntry: found, AspectRatios: spec.AspectRatios, Seconds: spec.Durations(), Resolutions: spec.Resolutions,
			Frames: spec.Frames, Audio: spec.Audio, Requires: spec.Requires, Pricing: spec.Pricing,
		})
	}
	result := map[string]any{"models": models, "count": len(models)}
	if cfg.VideoModel.Model != "" {
		result["default"] = mediaModelEntry{Provider: cfg.VideoModel.Provider, Model: cfg.VideoModel.Model, Default: true}
	}
	return result, nil
}

func videoSpecs(ctx context.Context, cfg *config.Root, providerName string) map[string]videogen.Spec {
	provider := config.ProviderByName(cfg, providerName)
	if provider == nil || !videogen.IsOpenRouter(provider.BaseURL) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	specs, err := videogen.Specs(ctx, provider.BaseURL)
	if err != nil {
		return nil
	}
	return specs
}
