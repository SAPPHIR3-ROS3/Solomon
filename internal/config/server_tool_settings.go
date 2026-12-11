package config

import (
	"encoding/json"
	"strings"
)

func validateServerSettingChange(root *Root, name string, value json.RawMessage) error {
	if err := validateGUIAdvancedSettings(map[string]json.RawMessage{name: value}); err != nil {
		return err
	}
	if name == "server_port" {
		return nil
	}
	directory := strings.TrimSpace(root.Server.DevDirectory)
	if directory == "" && (root.Server.DevMode == nil || !*root.Server.DevMode) {
		root.Server.DevDirectory = ""
		return nil
	}
	if name == "server.dev_mode" && !*root.Server.DevMode {
		return nil
	}
	normalized, err := ValidateDevDirectory(directory)
	if err != nil {
		return err
	}
	root.Server.DevDirectory = normalized
	return nil
}
