package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

var errChatModel = errors.New("invalid chat model")

type chatModelRequest struct {
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
}

func (req *chatModelRequest) normalize() error {
	req.Provider, req.Model = strings.TrimSpace(req.Provider), strings.TrimSpace(req.Model)
	if (req.Provider == "") != (req.Model == "") {
		return errors.New("provider and model must be set together")
	}
	if req.Provider == "" {
		return nil
	}
	cfg, err := config.LoadOptional()
	if err != nil {
		return err
	}
	if config.ProviderByName(cfg, req.Provider) == nil {
		return fmt.Errorf("unknown provider %q", req.Provider)
	}
	return nil
}

func loadChatConfig(sess *chatstore.Session) (*config.Root, *config.Provider, error) {
	if sess == nil || sess.ModelProvider == "" || sess.ModelID == "" {
		return loadChatRuntimeConfig()
	}
	cfg, err := config.LoadOptional()
	if err != nil {
		return nil, nil, err
	}
	if config.ProviderByName(cfg, sess.ModelProvider) == nil {
		return nil, nil, fmt.Errorf("%w: provider %q of this chat is no longer configured; select another model", errChatModel, sess.ModelProvider)
	}
	if err := config.AssignSessionModel(cfg, sess.ModelProvider, sess.ModelID); err != nil {
		return nil, nil, err
	}
	return runtimeProvider(cfg)
}

func chatModelErrorStatus(err error) int {
	if errors.Is(err, errChatModel) {
		return http.StatusBadRequest
	}
	return http.StatusServiceUnavailable
}

func logChatModel(chatID string, sess *chatstore.Session, cfg *config.Root) {
	params := map[string]any{"chat_id": logging.ShortID(chatID), "provider": cfg.Current.Provider, "model": cfg.Current.Model, "source": "default"}
	if sess.ModelProvider != "" {
		params["source"] = "chat"
	}
	if saved, err := config.LoadOptional(); err == nil && saved != nil {
		params["default_provider"], params["default_model"] = saved.Current.Provider, saved.Current.Model
	}
	logging.Diagnostic("chat model resolved", params)
}

func setChatModel(projectID string, sess *chatstore.Session, choice chatModelRequest) error {
	if choice.Provider == "" || (choice.Provider == sess.ModelProvider && choice.Model == sess.ModelID) {
		return nil
	}
	if err := chatstore.UpdateModel(projectID, sess.ID, choice.Provider, choice.Model); err != nil {
		return err
	}
	logging.Diagnostic("chat model changed", map[string]any{
		"chat_id": logging.ShortID(sess.ID), "provider": choice.Provider, "model": choice.Model,
		"previous_provider": sess.ModelProvider, "previous_model": sess.ModelID,
	})
	sess.ModelProvider, sess.ModelID = choice.Provider, choice.Model
	return nil
}

func apiChatModelFromSession(sess *chatstore.Session) *apiChatModel {
	if sess.ModelProvider == "" || sess.ModelID == "" {
		return nil
	}
	result := &apiChatModel{Provider: sess.ModelProvider, Model: sess.ModelID}
	cfg, err := config.LoadOptional()
	if err != nil || config.AssignCurrentModel(cfg, sess.ModelProvider, sess.ModelID) != nil {
		return result
	}
	result.ReasoningEffort, result.FastMode = cfg.ReasoningEffort, cfg.EffectiveFastMode()
	return result
}

func (a *chatAPI) handleChatModel(w http.ResponseWriter, r *http.Request, projectID, chatID string) {
	var req chatModelRequest
	if err := decodeJSONBody(w, r, &req, 8192); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	if err := req.normalize(); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	if req.Provider == "" {
		writeAPIError(w, http.StatusBadRequest, errors.New("provider and model are required"))
		return
	}
	sess, err := chatstore.ReadSession(projectID, chatID)
	if err == nil {
		err = setChatModel(projectID, sess, req)
	}
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, os.ErrNotExist) {
			status = http.StatusNotFound
		}
		writeAPIError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, apiChatModelFromSession(sess))
}

func chatSettingsSaver(cfg *config.Root) (func(*config.Root) error, error) {
	before, err := config.LoadOptional()
	if err != nil {
		return nil, err
	}
	if err := config.AssignCurrentModel(before, cfg.Current.Provider, cfg.Current.Model); err != nil {
		return nil, err
	}
	before.ReasoningEffort, before.FastMode = cfg.ReasoningEffort, cfg.FastMode
	return func(after *config.Root) error { return config.SaveChatChanges(before, after) }, nil
}

func rateLimitNoticeFor(provider, notice string) string {
	if provider == "" || notice == "" || strings.HasPrefix(notice, "provider: ") {
		return notice
	}
	return "provider: " + provider + "\n" + notice
}
