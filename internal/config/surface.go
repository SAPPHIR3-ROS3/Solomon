package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/gofrs/flock"
	toml "github.com/pelletier/go-toml/v2"
)

const (
	SurfaceACP  = "acp"
	SurfaceExec = "exec"
)

var ErrSurfaceProvider = errors.New("provider is not configured")

type SurfaceModel struct {
	Provider   string                          `toml:"provider"`
	Model      string                          `toml:"model"`
	ModelModes map[string]map[string]ModelMode `toml:"model_modes,omitempty"`
}

func surfacePath(name string) (string, error) {
	path, err := paths.ConfigPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "surfaces", name+".toml"), nil
}

func ReadSurface(name string) (*SurfaceModel, error) {
	path, err := surfacePath(name)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var saved SurfaceModel
	if err := toml.Unmarshal(raw, &saved); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &saved, nil
}

func updateSurface(name string, change func(*SurfaceModel) *SurfaceModel) (*SurfaceModel, error) {
	path, err := surfacePath(name)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	lock := flock.New(path + ".lock")
	if err := lock.Lock(); err != nil {
		return nil, err
	}
	defer lock.Unlock()
	saved, err := ReadSurface(name)
	if err != nil {
		return nil, err
	}
	next := change(saved)
	if next == nil {
		return saved, nil
	}
	raw, err := toml.Marshal(next)
	if err != nil {
		return nil, err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, raw, 0o600); err != nil {
		return nil, err
	}
	return next, os.Rename(temporary, path)
}

func UseSurface(root *Root, name string) error {
	if root == nil {
		return nil
	}
	saved, err := ReadSurface(name)
	if err != nil {
		return err
	}
	usable := func(surface *SurfaceModel) bool {
		return surface != nil && (name != SurfaceACP || ProviderByName(root, surface.Provider) != nil)
	}
	if !usable(saved) && root.Current.Model != "" && ProviderByName(root, root.Current.Provider) != nil {
		RememberCurrentModelMode(root)
		initial := &SurfaceModel{Provider: root.Current.Provider, Model: root.Current.Model, ModelModes: cloneModelModes(root.ModelModes)}
		params := map[string]any{"surface": name, "provider": initial.Provider, "model": initial.Model}
		written, err := updateSurface(name, func(current *SurfaceModel) *SurfaceModel {
			if usable(current) {
				return nil
			}
			return initial
		})
		if err != nil {
			params["error"] = err.Error()
			written = initial
		}
		logging.Diagnostic("surface model initialized", params)
		saved = written
	}
	if saved == nil {
		return nil
	}
	if ProviderByName(root, saved.Provider) == nil || strings.TrimSpace(saved.Model) == "" {
		return fmt.Errorf("%s model %q: %w", name, saved.Provider+"/"+saved.Model, ErrSurfaceProvider)
	}
	root.Current = Current{Provider: saved.Provider, Model: saved.Model}
	root.ReasoningEffort, root.FastMode = "", nil
	root.ModelModes = cloneModelModes(saved.ModelModes)
	applyModelMode(root, saved.Provider, saved.Model)
	return AssignSessionModel(root, saved.Provider, saved.Model)
}

func UpdateSurfaceMode(name, provider, model string, fallback ModelMode, change func(*ModelMode)) error {
	if provider == ciProviderName {
		return nil
	}
	_, err := updateSurface(name, func(saved *SurfaceModel) *SurfaceModel {
		if saved == nil {
			return nil
		}
		if saved.ModelModes == nil {
			saved.ModelModes = map[string]map[string]ModelMode{}
		}
		if saved.ModelModes[provider] == nil {
			saved.ModelModes[provider] = map[string]ModelMode{}
		}
		mode, ok := saved.ModelModes[provider][model]
		if !ok {
			mode = fallback
		}
		change(&mode)
		saved.ModelModes[provider][model] = mode
		return saved
	})
	return err
}

func SelectSessionModel(root *Root, choice string) error {
	if root == nil {
		return errors.New("config not loaded")
	}
	provider, model, ok := strings.Cut(strings.TrimSpace(choice), "/")
	if !ok || ProviderByName(root, provider) == nil {
		if ok {
			return fmt.Errorf("unknown provider %q", provider)
		}
		provider, model = root.Current.Provider, provider
	}
	return AssignSessionModel(root, provider, model)
}

func IsEnvironmentProvider(name string) bool { return name == ciProviderName }
