package catalog

import (
	"context"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands/connect"
	cursorauth "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/openai/codex"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelreasoning"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelsdev"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/videogen"
)

type Metadata struct {
	Context int      `json:"context"`
	Input   []string `json:"input"`
	Output  int      `json:"output"`
	Outputs []string `json:"outputs,omitempty"`
	Name    string   `json:"name,omitempty"`
}

type Provider struct {
	Reasoning           map[string]modelreasoning.Capability `json:"reasoning"`
	Metadata            map[string]Metadata                  `json:"metadata"`
	Complete            bool                                 `json:"complete"`
	Disabled            []string                             `json:"disabled,omitempty"`
	Error               string                               `json:"error,omitempty"`
	FastModels          []string                             `json:"fastModels"`
	ThinkingModels      []string                             `json:"thinkingModels"`
	ThinkingLevelModels []string                             `json:"thinkingLevelModels"`
	Variants            []string                             `json:"variants,omitempty"`
	Models              []string                             `json:"models"`
	Provider            string                               `json:"provider"`
	SupportsFastMode    bool                                 `json:"supportsFastMode"`
}

func discover(cfg *config.Root, provider config.Provider) Provider {
	ctx, cancel := context.WithTimeout(context.Background(), discoveryTimeout)
	defer cancel()
	ids, err := connect.ListModelsForProviderAll(ctx, detached(cfg), &provider)
	ids = unique(ids)
	entry := Provider{
		Complete:         err == nil && len(ids) > 0,
		Models:           ids,
		Provider:         provider.Name,
		Metadata:         make(map[string]Metadata),
		SupportsFastMode: config.FastModeSupportedByProvider(&provider),
	}
	if err != nil {
		entry.Error = err.Error()
		logging.Diagnostic("provider models unavailable", map[string]any{"provider": provider.Name, "auth": provider.EffectiveAuthKind(), "reason": err.Error()})
	}
	if len(ids) == 0 && provider.Name != config.ProviderNameChatGPTSub {
		entry.Models = unique(cfg.RecentModels[provider.Name])
	}
	entry.Reasoning = connect.ProviderReasoning(&provider, entry.Models)
	known, _ := modelsdev.Load(ctx)
	for _, id := range entry.Models {
		model, ok := known.Lookup(provider.Name, provider.BaseURL, id)
		if outputs := videogen.OutputModalities(&provider, id, model, ok); ok || len(outputs) > 0 {
			entry.Metadata[id] = Metadata{Context: model.Limit.Context, Input: model.Modalities.Input, Output: model.Limit.Output, Outputs: outputs}
		}
		if provider.Name == config.ProviderNameChatGPTSub {
			if inputs := codex.ModelInputModalities(id); len(inputs) > 0 {
				info := entry.Metadata[id]
				info.Input = inputs
				entry.Metadata[id] = info
			}
		}
	}
	if provider.IsCursorSub() {
		entry.FastModels = connect.CursorFastModels()
		entry.ThinkingModels = connect.CursorThinkingToggleModels()
		entry.ThinkingLevelModels = connect.CursorThinkingLevelModels()
		entry.Variants = cursorauth.VariantIDs()
	}
	return entry
}

// adopt records what the daemon learned about the models, as listing them in
// this process would have done.
func (p Provider) adopt(provider *config.Provider) {
	for id, capability := range p.Reasoning {
		config.StoreModelReasoning(provider, id, capability)
	}
	if provider.IsCursorSub() && p.Complete && len(p.FastModels)+len(p.ThinkingModels)+len(p.ThinkingLevelModels)+len(p.Variants) > 0 {
		cursorauth.SetModelCaps(cursorauth.ModelCaps{
			IDs: p.Models, Fast: p.FastModels, ThinkingToggle: p.ThinkingModels, ThinkingLevels: p.ThinkingLevelModels, Variants: p.Variants,
		})
	}
}

// detached copies the providers, because listing models can refresh a token
// while the configuration is in use elsewhere.
func detached(cfg *config.Root) *config.Root {
	copied := *cfg
	copied.Providers = make(map[string]*config.Provider, len(cfg.Providers))
	for name, provider := range cfg.Providers {
		if provider != nil {
			clone := *provider
			copied.Providers[name] = &clone
		}
	}
	return &copied
}

func unique(ids []string) []string {
	result := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" && !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	return result
}

const (
	discoveryTimeout = 55 * time.Second
	lifetime         = time.Minute
	failedLifetime   = 10 * time.Second
)
