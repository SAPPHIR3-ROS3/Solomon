package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/catalog"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

const listImageModelsDescription = "List image generation models available from the configured providers, the chat model's provider first, marking the default chosen in the model picker's Image tab (or the first listed when unset). Pass a listed provider and model to generateImage to use a different model. ImageModels fields: Models []ImageModel{Provider, Model, Default}, Count, Default *ImageModel."

type mediaModelEntry struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Default  bool   `json:"default,omitempty"`
}

func execListImageModels(ctx context.Context, env *Env, _ json.RawMessage) (any, error) {
	cfg := latestConfig(env)
	if cfg == nil {
		return nil, fmt.Errorf("listImageModels: configuration is not loaded")
	}
	models := availableMediaModels(ctx, cfg, "image", cfg.ImageModel)
	result := map[string]any{"models": models, "count": len(models)}
	if cfg.ImageModel.Model != "" {
		result["default"] = mediaModelEntry{Provider: cfg.ImageModel.Provider, Model: cfg.ImageModel.Model, Default: true}
	} else if len(models) > 0 {
		models[0].Default = true
		result["default"] = models[0]
	}
	return result, nil
}

func firstImageModel(models []mediaModelEntry, providerName string) (mediaModelEntry, bool) {
	for _, entry := range models {
		if providerName == "" || entry.Provider == providerName {
			return entry, true
		}
	}
	return mediaModelEntry{}, false
}

// availableMediaModels lists the models of all providers that produce output, the chat model's provider first.
func availableMediaModels(ctx context.Context, cfg *config.Root, output string, chosen config.Current) []mediaModelEntry {
	providers := slices.DeleteFunc(config.ProviderList(cfg), func(provider config.Provider) bool {
		return provider.IsClaudeSub() || provider.EffectiveAPIProtocol() == config.APIProtocolAnthropic
	})
	slices.SortStableFunc(providers, func(a, b config.Provider) int {
		return boolRank(a.Name != cfg.Current.Provider) - boolRank(b.Name != cfg.Current.Provider)
	})
	models := []mediaModelEntry{}
	found, err := catalog.Load(ctx, cfg, providers, false)
	if err != nil {
		return models
	}
	for _, provider := range found {
		if provider.Error != "" {
			continue
		}
		hidden := config.HiddenModelIDs(cfg, provider.Provider, provider.Models)
		for _, id := range provider.Models {
			if slices.Contains(hidden, id) || !slices.Contains(provider.Metadata[id].Outputs, output) {
				continue
			}
			isDefault := provider.Provider == chosen.Provider && id == chosen.Model
			models = append(models, mediaModelEntry{Provider: provider.Provider, Model: id, Default: isDefault})
		}
	}
	return models
}

func boolRank(value bool) int {
	if value {
		return 1
	}
	return 0
}
