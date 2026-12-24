package server

import (
	"context"
	"errors"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelreasoning"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands/connect"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/openai/codex"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelsdev"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/providerui"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/videogen"
)

const modelCatalogTTL = time.Minute

type modelAPI struct {
	mu        sync.Mutex
	catalog   apiModelCatalog
	catalogAt time.Time
}

type apiModelChoice struct {
	Model    string `json:"model"`
	Provider string `json:"provider"`
}

type apiCurrentModel struct {
	FastMode        bool   `json:"fastMode"`
	Model           string `json:"model"`
	Provider        string `json:"provider"`
	ReasoningEffort string `json:"reasoningEffort"`
}

type apiModelMetadata struct {
	Context int      `json:"context"`
	Input   []string `json:"input"`
	Output  int      `json:"output"`
	Outputs []string `json:"outputs,omitempty"`
	Name    string   `json:"name,omitempty"`
}

type apiProviderCatalog struct {
	Reasoning           map[string]modelreasoning.Capability `json:"reasoning"`
	Metadata            map[string]apiModelMetadata          `json:"metadata"`
	Complete            bool                                 `json:"complete"`
	Disabled            []string                             `json:"disabled,omitempty"`
	FastModels          []string                             `json:"fastModels"`
	ThinkingModels      []string                             `json:"thinkingModels"`
	ThinkingLevelModels []string                             `json:"thinkingLevelModels"`
	Models              []string                             `json:"models"`
	Provider            string                               `json:"provider"`
	SupportsFastMode    bool                                 `json:"supportsFastMode"`
}

type apiModelCatalog struct {
	Current   apiModelChoice       `json:"current"`
	Image     *apiModelChoice      `json:"image,omitempty"`
	Video     *apiModelChoice      `json:"video,omitempty"`
	Providers []apiProviderCatalog `json:"providers"`
	Recent    []apiModelChoice     `json:"recent"`
}

type apiModelVisibility struct {
	Enabled  bool   `json:"enabled"`
	Model    string `json:"model"`
	Provider string `json:"provider"`
}

func newModelAPI() *modelAPI { return &modelAPI{} }

func (a *modelAPI) handleCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	forceRefresh := r.URL.Query().Get("refresh") == "1"
	if forceRefresh {
		codex.ResolveClientVersion(r.Context(), true)
	}
	catalog, err := a.loadCatalog(forceRefresh)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	// Visibility may have changed while provider requests were running, or
	// while the model catalog was cached. Always overlay the latest preferences.
	visibility, loadErr := config.ReadModelVisibility()
	if loadErr != nil {
		writeAPIError(w, http.StatusInternalServerError, loadErr)
		return
	}
	providers := append([]apiProviderCatalog(nil), catalog.Providers...)
	for i := range providers {
		providers[i].Disabled = config.HiddenModelIDs(visibility, providers[i].Provider, providers[i].Models)
		switch providers[i].Provider {
		case config.ProviderNameChatGPTSub:
			providers[i].Metadata = withImageName(providers[i].Metadata, imagegen.AutoModel)
		case config.ProviderNameCursorSub:
			providers[i].Metadata = withImageName(providers[i].Metadata, imagegen.CursorModel)
		}
	}
	catalog.Providers = providers
	catalog.Image, catalog.Video = nil, nil
	if cfg, cfgErr := config.Load(); cfgErr == nil {
		catalog.Current = currentModelChoice(cfg)
		catalog.Recent = recentModelChoices(cfg)
		catalog.Image = defaultImageChoice(cfg, providers)
		if cfg.VideoModel.Provider != "" && cfg.VideoModel.Model != "" {
			catalog.Video = &apiModelChoice{Model: cfg.VideoModel.Model, Provider: cfg.VideoModel.Provider}
		}
	}
	writeJSON(w, http.StatusOK, catalog)
}

func currentModelChoice(cfg *config.Root) apiModelChoice {
	return apiModelChoice{Model: strings.TrimSpace(cfg.Current.Model), Provider: strings.TrimSpace(cfg.Current.Provider)}
}

func recentModelChoices(cfg *config.Root) []apiModelChoice {
	choices := []apiModelChoice{}
	for _, recent := range config.RecentModelUseEntries(cfg, cfg.Current.Provider) {
		choices = append(choices, apiModelChoice{Model: recent.Model, Provider: recent.Provider})
	}
	return choices
}

func withImageName(metadata map[string]apiModelMetadata, model string) map[string]apiModelMetadata {
	info, ok := metadata[model]
	if !ok {
		return metadata
	}
	info.Name = imagegen.ModelName(model)
	metadata = maps.Clone(metadata)
	metadata[model] = info
	return metadata
}

func defaultImageChoice(cfg *config.Root, providers []apiProviderCatalog) *apiModelChoice {
	if cfg.ImageModel.Provider != "" && cfg.ImageModel.Model != "" {
		return &apiModelChoice{Model: cfg.ImageModel.Model, Provider: cfg.ImageModel.Provider}
	}
	ordered := append([]apiProviderCatalog(nil), providers...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].Provider == cfg.Current.Provider && ordered[j].Provider != cfg.Current.Provider
	})
	for _, provider := range ordered {
		for _, id := range provider.Models {
			if !slices.Contains(provider.Disabled, id) && slices.Contains(provider.Metadata[id].Outputs, "image") {
				return &apiModelChoice{Model: id, Provider: provider.Provider}
			}
		}
	}
	return nil
}

func (a *modelAPI) handleImageModel(w http.ResponseWriter, r *http.Request) {
	handleMediaModel(w, r, config.UpdateImageModel)
}

func (a *modelAPI) handleVideoModel(w http.ResponseWriter, r *http.Request) {
	handleMediaModel(w, r, config.UpdateVideoModel)
}

func handleMediaModel(w http.ResponseWriter, r *http.Request, update func(provider, model string) (*config.Root, error)) {
	if r.Method != http.MethodPut {
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var request apiModelChoice
	if err := decodeJSONBody(w, r, &request, 8192); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	request.Provider = strings.TrimSpace(request.Provider)
	request.Model = strings.TrimSpace(request.Model)
	if request.Provider == "" || request.Model == "" {
		writeAPIError(w, http.StatusBadRequest, errors.New("provider and model are required"))
		return
	}
	if _, err := update(request.Provider, request.Model); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, request)
}

func (a *modelAPI) handleCurrent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var request struct {
		Model    string `json:"model"`
		Provider string `json:"provider"`
	}
	if err := decodeJSONBody(w, r, &request, 8192); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	request.Provider = strings.TrimSpace(request.Provider)
	request.Model = strings.TrimSpace(request.Model)
	if request.Provider == "" || request.Model == "" {
		writeAPIError(w, http.StatusBadRequest, errors.New("provider and model are required"))
		return
	}
	saved, err := config.UpdateCurrentModel(request.Provider, request.Model)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	a.invalidate()
	writeJSON(w, http.StatusOK, apiCurrentModel{
		Model:           request.Model,
		Provider:        request.Provider,
		ReasoningEffort: saved.ReasoningEffort,
		FastMode:        saved.EffectiveFastMode(),
	})
}

func (a *modelAPI) handleVisibility(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var request struct {
		Enabled  *bool  `json:"enabled"`
		Model    string `json:"model"`
		Provider string `json:"provider"`
	}
	if err := decodeJSONBody(w, r, &request, 8192); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	request.Provider = strings.TrimSpace(request.Provider)
	request.Model = strings.TrimSpace(request.Model)
	if request.Enabled == nil || request.Provider == "" || request.Model == "" {
		writeAPIError(w, http.StatusBadRequest, errors.New("provider, model and enabled are required"))
		return
	}
	if err := config.UpdateModelVisibility(request.Provider, request.Model, *request.Enabled); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	a.invalidate()
	writeJSON(w, http.StatusOK, apiModelVisibility{Enabled: *request.Enabled, Model: request.Model, Provider: request.Provider})
}

func (a *modelAPI) handleConnectProvider(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var request struct {
		APIKey  string `json:"apiKey"`
		BaseURL string `json:"baseURL"`
		Kind    int    `json:"kind"`
		Name    string `json:"name"`
	}
	if err := decodeJSONBody(w, r, &request, 32<<10); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	result, err := providerui.Connect(r.Context(), providerui.ConnectRequest{
		APIKey: request.APIKey, BaseURL: request.BaseURL, Kind: request.Kind, Name: request.Name,
	})
	a.invalidate() // A connection may be saved even if model discovery failed.
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, apiModelChoice{Model: result.CurrentModel, Provider: result.CurrentProvider})
}

func (a *modelAPI) invalidate() {
	a.mu.Lock()
	a.catalogAt = time.Time{}
	a.mu.Unlock()
}

func (a *modelAPI) loadCatalog(forceRefresh bool) (apiModelCatalog, error) {
	a.mu.Lock()
	if !forceRefresh && !a.catalogAt.IsZero() && time.Since(a.catalogAt) < modelCatalogTTL {
		catalog := a.catalog
		a.mu.Unlock()
		return catalog, nil
	}
	a.mu.Unlock()

	cfg, err := config.Load()
	if err != nil {
		return apiModelCatalog{}, err
	}
	catalog := apiModelCatalog{
		Current:   currentModelChoice(cfg),
		Providers: []apiProviderCatalog{},
		Recent:    recentModelChoices(cfg),
	}

	providers := config.ProviderList(cfg)
	filtered := make([]config.Provider, 0, len(providers))
	for _, provider := range providers {
		if provider.Name == config.ProviderNameCursorAPI && !config.ProviderCredentialsReady(&provider) {
			continue
		}
		filtered = append(filtered, provider)
	}
	catalog.Providers = make([]apiProviderCatalog, len(filtered))
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	modelsCatalog, _ := modelsdev.Load(ctx)
	var waitGroup sync.WaitGroup
	waitGroup.Add(len(filtered))
	for index := range filtered {
		index := index
		provider := filtered[index]
		go func() {
			defer waitGroup.Done()
			ids, listErr := connect.ListModelsForProviderAll(ctx, cfg, &provider)
			ids = uniqueModelIDs(ids)
			liveCatalog := listErr == nil && len(ids) > 0
			if len(ids) == 0 && provider.Name != config.ProviderNameChatGPTSub {
				ids = uniqueModelIDs(cfg.RecentModels[provider.Name])
			}
			if provider.Name == cfg.Current.Provider && provider.Name != config.ProviderNameChatGPTSub {
				ids = ensureModelFirst(ids, cfg.Current.Model)
			}
			entry := apiProviderCatalog{
				Complete:         liveCatalog,
				Reasoning:        connect.ProviderReasoning(&provider, ids),
				Disabled:         config.HiddenModelIDs(cfg, provider.Name, ids),
				Models:           ids,
				Provider:         provider.Name,
				SupportsFastMode: config.FastModeSupportedByProvider(&provider),
			}
			entry.Metadata = make(map[string]apiModelMetadata)
			for _, id := range ids {
				model, ok := modelsCatalog.Lookup(provider.Name, provider.BaseURL, id)
				if outputs := videogen.OutputModalities(&provider, id, model, ok); ok || len(outputs) > 0 {
					entry.Metadata[id] = apiModelMetadata{Context: model.Limit.Context, Input: model.Modalities.Input, Output: model.Limit.Output, Outputs: outputs}
				}
			}
			if provider.Name == config.ProviderNameChatGPTSub {
				for _, id := range ids {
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
			}
			catalog.Providers[index] = entry
		}()
	}
	waitGroup.Wait()
	a.mu.Lock()
	a.catalog = catalog
	a.catalogAt = time.Now()
	a.mu.Unlock()
	return catalog, nil
}

func uniqueModelIDs(ids []string) []string {
	result := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	sort.Strings(result)
	return result
}

func ensureModelFirst(ids []string, current string) []string {
	current = strings.TrimSpace(current)
	if current == "" {
		return ids
	}
	found := false
	for _, id := range ids {
		if id == current {
			found = true
			break
		}
	}
	if !found {
		return ids
	}
	result := []string{current}
	for _, id := range ids {
		if id != current {
			result = append(result, id)
		}
	}
	return result
}
