package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands/connect"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelreasoning"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
)

type state struct {
	Session    *chatstore.Session                     `json:"session"`
	Provider   string                                 `json:"provider"`
	Model      string                                 `json:"model"`
	Reasoning  string                                 `json:"reasoning"`
	FastMode   *bool                                  `json:"fastMode,omitempty"`
	ModelModes map[string]map[string]config.ModelMode `json:"modelModes,omitempty"`
	Access     sessionAccess                          `json:"access,omitzero"`
	CostUSD    *float64                               `json:"costUSD,omitempty"`
}

func (r *runner) StopReason() string {
	switch r.runtime.LastFinishReason {
	case llm.FinishReasonLength:
		return "max_tokens"
	case llm.FinishReasonContentFilter:
		return "refusal"
	default:
		return "end_turn"
	}
}
func (r *runner) Snapshot() (json.RawMessage, error) {
	sess, err := r.runtime.SnapshotSession()
	if err != nil {
		return nil, err
	}
	return json.Marshal(state{Session: sess, Provider: r.runtime.Prov.Name, Model: r.runtime.Model, Reasoning: r.runtime.Cfg.ReasoningEffort, FastMode: r.runtime.Cfg.FastMode, ModelModes: r.runtime.Cfg.ModelModes, Access: r.access, CostUSD: r.meter.total()})
}
func (r *runner) Restore(data json.RawMessage) error {
	return r.RestoreContext(context.Background(), data)
}
func (r *runner) RestoreContext(ctx context.Context, data json.RawMessage) error {
	var saved state
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	if saved.Session == nil {
		return fmt.Errorf("missing saved conversation")
	}
	chatstore.FinishSessionLoad(saved.Session)
	r.runtime.Session = saved.Session
	if saved.ModelModes != nil {
		r.runtime.Cfg.ModelModes = saved.ModelModes
	}
	if err := r.Configure(ctx, "model", saved.Provider+"/"+saved.Model); err != nil {
		return err
	}
	r.runtime.Cfg.ReasoningEffort = saved.Reasoning
	if saved.FastMode != nil {
		r.runtime.Cfg.FastMode = saved.FastMode
	}
	config.RememberCurrentModelMode(r.runtime.Cfg)
	r.access = saved.Access
	r.applyAccess()
	r.meter.restore(saved.CostUSD)
	r.plan.name = saved.Session.ActivePlanName
	return nil
}
func (r *runner) Configure(ctx context.Context, key, value string) error {
	switch key {
	case "mode":
		switch value {
		case "code":
			r.runtime.Mode = "agent"
		case "chat":
			r.runtime.Mode = "chat"
		default:
			return fmt.Errorf("unknown mode")
		}
		return nil
	case "files", "web", "usage":
		return r.configureAccess(key, value)
	case "reasoning":
		effort := ""
		if value != "default" {
			var err error
			effort, err = config.ParseReasoningEffortToken(value)
			if err != nil {
				return err
			}
		}
		capability := r.reasoningCapability()
		if capability.Known && capability.Resolve(effort) != effort {
			return fmt.Errorf("reasoning level %q is not supported by this model", effort)
		}
		if err := r.saveModelMode(func(mode *config.ModelMode) { mode.ReasoningEffort = effort }); err != nil {
			return err
		}
		r.runtime.Cfg.ReasoningEffort = effort
		config.RememberCurrentModelMode(r.runtime.Cfg)
		return nil
	case "fast":
		if value != "on" && value != "off" {
			return fmt.Errorf("fast mode must be on or off")
		}
		if !llm.FastModeAvailable(r.runtime.Prov, r.runtime.Model) {
			return fmt.Errorf("fast mode is not supported by this model")
		}
		enabled := value == "on"
		if err := r.saveModelMode(func(mode *config.ModelMode) { mode.FastMode = &enabled }); err != nil {
			return err
		}
		r.runtime.Cfg.FastMode = &enabled
		config.RememberCurrentModelMode(r.runtime.Cfg)
		return nil
	case "model":
		provider, model, ok := strings.Cut(value, "/")
		if !ok {
			provider = r.runtime.Prov.Name
			model = value
		}
		p := config.ProviderByName(r.runtime.Cfg, provider)
		if p == nil || model == "" {
			return fmt.Errorf("unknown provider or model")
		}
		cfgCopy := *r.runtime.Cfg
		cfgCopy.ModelModes = cloneModelModes(r.runtime.Cfg.ModelModes)
		saved, err := config.ReadSurface(config.SurfaceACP)
		if err != nil {
			return err
		}
		if saved != nil {
			for name, modes := range saved.ModelModes {
				if cfgCopy.ModelModes[name] == nil {
					cfgCopy.ModelModes[name] = map[string]config.ModelMode{}
				}
				for id, mode := range modes {
					cfgCopy.ModelModes[name][id] = mode
				}
			}
		}
		if err := config.AssignSessionModel(&cfgCopy, provider, model); err != nil {
			return err
		}
		backend, err := llm.NewCompletionBackend(ctx, &cfgCopy, p)
		if err != nil {
			return err
		}
		r.runtime.Cfg = &cfgCopy
		r.runtime.Prov = p
		r.runtime.Model = model
		r.runtime.Backend = backend
		if client, ok := llm.OpenAIClientFromBackend(backend); ok {
			r.runtime.Client = client
		}
		return nil
	default:
		return fmt.Errorf("unknown config option: %s", key)
	}
}
func (r *runner) Configuration() map[string]any {
	current := r.runtime.Prov.Name + "/" + r.runtime.Model
	models := []any{map[string]any{"value": current, "name": current}}
	seen := map[string]bool{current: true}
	for _, id := range r.models {
		if !seen[id] {
			models = append(models, map[string]any{"value": id, "name": id})
			seen[id] = true
		}
	}
	for provider, ids := range r.runtime.Cfg.RecentModels {
		if saved := config.ProviderByName(r.runtime.Cfg, provider); saved == nil || config.MissingAPIKey(saved) {
			continue
		}
		for _, model := range ids {
			id := provider + "/" + model
			if !seen[id] {
				models = append(models, map[string]any{"value": id, "name": id})
				seen[id] = true
			}
		}
	}
	capability := r.reasoningCapability()
	efforts := []any{}
	for _, id := range capability.Options() {
		efforts = append(efforts, map[string]any{"value": id, "name": id})
	}
	effort := capability.Resolve(r.runtime.Cfg.ReasoningEffort)
	r.runtime.Cfg.ReasoningEffort = effort
	reasoningName := "Reasoning effort"
	if !capability.Known {
		reasoningName += " (reasoning levels unknown)"
	}
	legacy := make([]any, 0, len(models))
	for _, option := range models {
		m := option.(map[string]any)
		legacy = append(legacy, map[string]any{"modelId": m["value"], "name": m["name"]})
	}
	options := []any{map[string]any{"id": "model", "name": "Model", "category": "model", "type": "select", "currentValue": current, "options": models}}
	if len(efforts) > 0 {
		options = append(options, map[string]any{"id": "reasoning", "name": reasoningName, "category": "thought_level", "type": "select", "currentValue": effort, "options": efforts})
	}
	if llm.FastModeAvailable(r.runtime.Prov, r.runtime.Model) {
		options = append(options, map[string]any{"id": "fast", "name": "Fast mode", "description": "Faster responses, usually at a higher usage cost", "category": "speed", "type": "boolean", "currentValue": r.runtime.Cfg.EffectiveFastMode()})
	}
	options = append(options, r.accessOptions()...)
	return map[string]any{"models": map[string]any{"currentModelId": current, "availableModels": legacy}, "configOptions": options}
}
func cloneModelModes(source map[string]map[string]config.ModelMode) map[string]map[string]config.ModelMode {
	result := map[string]map[string]config.ModelMode{}
	for provider, modes := range source {
		result[provider] = map[string]config.ModelMode{}
		for model, mode := range modes {
			result[provider][model] = mode
		}
	}
	return result
}

func (r *runner) saveModelMode(change func(*config.ModelMode)) error {
	fast := r.runtime.Cfg.EffectiveFastMode()
	current := config.ModelMode{ReasoningEffort: r.runtime.Cfg.ReasoningEffort, FastMode: &fast}
	return config.UpdateSurfaceMode(config.SurfaceACP, r.runtime.Prov.Name, r.runtime.Model, current, change)
}

func (r *runner) reasoningCapability() modelreasoning.Capability {
	return connect.ProviderReasoning(r.runtime.Prov, []string{r.runtime.Model})[r.runtime.Model]
}
