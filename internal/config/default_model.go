package config

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	toml "github.com/pelletier/go-toml/v2"
)

type modelDefaults struct {
	Current         Current                         `toml:"current"`
	ReasoningEffort string                          `toml:"reasoning_effort"`
	FastMode        *bool                           `toml:"fast_mode"`
	ModelModes      map[string]map[string]ModelMode `toml:"model_modes"`
}

func storedModelDefaults(path string) (modelDefaults, bool) {
	var stored modelDefaults
	raw, err := os.ReadFile(path)
	if err != nil || toml.Unmarshal(raw, &stored) != nil {
		return modelDefaults{}, false
	}
	return stored, true
}

func AssignSessionModel(root *Root, provider, model string) error {
	if err := AssignCurrentModel(root, provider, model); err != nil {
		return err
	}
	KeepDefaultModel(root)
	return nil
}

func KeepDefaultModel(root *Root) {
	root.currentSnapshot = root.Current
}

func keepStoredModelDefaults(root *Root, file *rootFile, stored modelDefaults) {
	if root == nil || root.Current != root.currentSnapshot || stored.Current == root.Current {
		return
	}
	modes := cloneModelModes(stored.ModelModes)
	if mode, ok := root.ModelModes[root.Current.Provider][root.Current.Model]; ok {
		if modes[root.Current.Provider] == nil {
			modes[root.Current.Provider] = map[string]ModelMode{}
		}
		modes[root.Current.Provider][root.Current.Model] = mode
	}
	file.Current, file.ReasoningEffort, file.FastMode, file.ModelModes = stored.Current, stored.ReasoningEffort, stored.FastMode, modes
}

func cloneModelModes(source map[string]map[string]ModelMode) map[string]map[string]ModelMode {
	result := make(map[string]map[string]ModelMode, len(source))
	for provider, modes := range source {
		result[provider] = maps.Clone(modes)
	}
	return result
}

func logCurrentChange(before, after Current) {
	if before == after {
		return
	}
	params := map[string]any{
		"previous_provider": before.Provider, "previous_model": before.Model,
		"provider": after.Provider, "model": after.Model,
		"process": filepath.Base(os.Args[0]),
	}
	if pc, _, _, ok := runtime.Caller(3); ok {
		params["writer"] = filepath.Base(runtime.FuncForPC(pc).Name())
	}
	logging.Diagnostic("default model changed", params)
}
