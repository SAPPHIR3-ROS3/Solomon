package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands/connect"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelsdev"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/videogen"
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
	ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	catalog, _ := modelsdev.Load(ctx)
	providers := config.ProviderList(cfg)
	slices.SortStableFunc(providers, func(a, b config.Provider) int {
		return boolRank(a.Name != cfg.Current.Provider) - boolRank(b.Name != cfg.Current.Provider)
	})
	found := make([][]mediaModelEntry, len(providers))
	var wg sync.WaitGroup
	for i := range providers {
		provider := providers[i]
		if provider.IsClaudeSub() || provider.EffectiveAPIProtocol() == config.APIProtocolAnthropic {
			continue
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ids, err := connect.ListModelsForProviderAll(ctx, cfg, &provider)
			if err != nil {
				return
			}
			hidden := config.HiddenModelIDs(cfg, provider.Name, ids)
			for _, id := range ids {
				if slices.Contains(hidden, id) {
					continue
				}
				model, ok := catalog.Lookup(provider.Name, provider.BaseURL, id)
				if !slices.Contains(videogen.OutputModalities(&provider, id, model, ok), output) {
					continue
				}
				isDefault := provider.Name == chosen.Provider && id == chosen.Model
				found[i] = append(found[i], mediaModelEntry{Provider: provider.Name, Model: id, Default: isDefault})
			}
		}(i)
	}
	wg.Wait()
	models := []mediaModelEntry{}
	for _, entries := range found {
		models = append(models, entries...)
	}
	return models
}

func boolRank(value bool) int {
	if value {
		return 1
	}
	return 0
}
