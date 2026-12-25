package server

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/openai/codex"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/catalog"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/providerui"
)

type modelAPI struct{}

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

type apiModelCatalog struct {
	Current   apiModelChoice     `json:"current"`
	Image     *apiModelChoice    `json:"image,omitempty"`
	Video     *apiModelChoice    `json:"video,omitempty"`
	Providers []catalog.Provider `json:"providers"`
	Recent    []apiModelChoice   `json:"recent"`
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
	cfg, err := config.Load()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	// Processes that name the providers get the models in the provider's order.
	names := r.URL.Query()["provider"]
	providers, err := catalog.Discover(r.Context(), cfg, listedProviders(cfg, names), forceRefresh)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	// The selection and visibility may have changed while provider requests
	// were running. Always overlay the latest preferences.
	if cfg, err = config.Load(); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	visibility, err := config.ReadModelVisibility()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	for i := range providers {
		if len(names) == 0 {
			providers[i].Models = slices.Sorted(slices.Values(providers[i].Models))
			if providers[i].Provider == cfg.Current.Provider && providers[i].Provider != config.ProviderNameChatGPTSub {
				providers[i].Models = ensureModelFirst(providers[i].Models, cfg.Current.Model)
			}
		}
		providers[i].Disabled = config.HiddenModelIDs(visibility, providers[i].Provider, providers[i].Models)
		switch providers[i].Provider {
		case config.ProviderNameChatGPTSub:
			providers[i].Metadata = withImageName(providers[i].Metadata, imagegen.AutoModel)
		case config.ProviderNameCursorSub:
			providers[i].Metadata = withImageName(providers[i].Metadata, imagegen.CursorModel)
		}
	}
	models := apiModelCatalog{
		Current:   currentModelChoice(cfg),
		Image:     defaultImageChoice(cfg, providers),
		Providers: providers,
		Recent:    recentModelChoices(cfg),
	}
	if cfg.VideoModel.Provider != "" && cfg.VideoModel.Model != "" {
		models.Video = &apiModelChoice{Model: cfg.VideoModel.Model, Provider: cfg.VideoModel.Provider}
	}
	writeJSON(w, http.StatusOK, models)
}

func listedProviders(cfg *config.Root, names []string) []config.Provider {
	return slices.DeleteFunc(config.ProviderList(cfg), func(provider config.Provider) bool {
		if len(names) > 0 {
			return !slices.Contains(names, provider.Name)
		}
		return provider.Name == config.ProviderNameCursorAPI && !config.ProviderCredentialsReady(&provider)
	})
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

func withImageName(metadata map[string]catalog.Metadata, model string) map[string]catalog.Metadata {
	info, ok := metadata[model]
	if !ok {
		return metadata
	}
	info.Name = imagegen.ModelName(model)
	metadata = maps.Clone(metadata)
	metadata[model] = info
	return metadata
}

func defaultImageChoice(cfg *config.Root, providers []catalog.Provider) *apiModelChoice {
	if cfg.ImageModel.Provider != "" && cfg.ImageModel.Model != "" {
		return &apiModelChoice{Model: cfg.ImageModel.Model, Provider: cfg.ImageModel.Provider}
	}
	ordered := append([]catalog.Provider(nil), providers...)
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
	catalog.Invalidate()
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
	catalog.Invalidate()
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
	catalog.Invalidate() // A connection may be saved even if model discovery failed.
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, apiModelChoice{Model: result.CurrentModel, Provider: result.CurrentProvider})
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
