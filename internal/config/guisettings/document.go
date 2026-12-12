package guisettings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	toml "github.com/pelletier/go-toml/v2"
)

func Decode(data []byte) (Settings, error) {
	var file struct {
		GUI          Settings            `toml:"gui"`
		HiddenModels map[string][]string `toml:"hidden_models"`
	}
	if err := toml.Unmarshal(data, &file); err != nil {
		return Settings{}, err
	}
	var sections struct {
		GUI map[string]any `toml:"gui"`
	}
	if err := toml.Unmarshal(data, &sections); err != nil {
		return Settings{}, err
	}
	_, modelsConfigured := sections.GUI["models"]
	if file.GUI.Models.HiddenModels == nil && !modelsConfigured {
		file.GUI.Models.HiddenModels = file.HiddenModels
		home, err := paths.SolomonHome()
		if err != nil {
			return Settings{}, err
		}
		legacy, err := os.ReadFile(filepath.Join(home, "model-visibility.json"))
		if err == nil {
			if err := json.Unmarshal(legacy, &file.GUI.Models.HiddenModels); err != nil {
				return Settings{}, fmt.Errorf("read legacy model visibility: %w", err)
			}
		} else if !os.IsNotExist(err) {
			return Settings{}, err
		}
	}
	if file.GUI.Models.HiddenModels == nil {
		file.GUI.Models.HiddenModels = map[string][]string{}
	}
	return file.GUI, nil
}

func Merge(document map[string]any, gui Settings) error {
	encoded, err := toml.Marshal(gui)
	if err != nil {
		return err
	}
	var subtree map[string]any
	if err := toml.Unmarshal(encoded, &subtree); err != nil {
		return err
	}
	// Keep empty model preferences explicit so migrated sidecar values cannot
	// reappear after the last hidden model is enabled.
	models := subtree["models"].(map[string]any)
	hidden := map[string]any{}
	for provider, ids := range gui.Models.HiddenModels {
		hidden[provider] = ids
	}
	models["hidden_models"] = hidden
	// Preserve future GUI fields when a client updates a known preference.
	existing, _ := document["gui"].(map[string]any)
	if existing == nil {
		existing = map[string]any{}
	}
	for section, value := range subtree {
		fields, ok := value.(map[string]any)
		current, _ := existing[section].(map[string]any)
		if ok && current != nil {
			for key, field := range fields {
				current[key] = field
			}
		} else {
			existing[section] = value
		}
	}
	document["gui"] = existing
	delete(document, "hidden_models")
	return nil
}
