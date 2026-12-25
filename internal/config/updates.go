package config

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	toml "github.com/pelletier/go-toml/v2"
)

const (
	UpdateChannelStable  = "stable"
	UpdateChannelNightly = "nightly"
)

type UpdateSettings struct {
	Channel     string
	AutoUpdate  bool
	AutoUpgrade bool
}

func (r *Root) AutoUpdateEnabled() bool {
	return r != nil && r.AutoUpdate != nil && *r.AutoUpdate
}

func (r *Root) AutoUpgradeEnabled() bool {
	return r.AutoUpdateEnabled() && (r.AutoUpgrade == nil || *r.AutoUpgrade)
}

func (r *Root) EffectiveUpdateChannel() string {
	if r != nil && r.UpdateChannel == UpdateChannelNightly {
		return UpdateChannelNightly
	}
	return UpdateChannelStable
}

func ReadUpdateSettings() UpdateSettings {
	settings := UpdateSettings{Channel: UpdateChannelStable}
	path, err := paths.ConfigPath()
	if err != nil {
		return settings
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return settings
	}
	var root Root
	if toml.Unmarshal(data, &root) != nil {
		return settings
	}
	return UpdateSettings{
		Channel:     root.EffectiveUpdateChannel(),
		AutoUpdate:  root.AutoUpdateEnabled(),
		AutoUpgrade: root.AutoUpgradeEnabled(),
	}
}

func SaveUpdateChannel(channel string) error {
	raw, err := json.Marshal(channel)
	if err != nil {
		return err
	}
	_, err = UpdateGUIPreferences(GUISettingsPatch{Advanced: map[string]json.RawMessage{"update_channel": raw}})
	return err
}

func validateUpdateChannel(raw json.RawMessage) error {
	var channel string
	if err := json.Unmarshal(raw, &channel); err != nil {
		return fmt.Errorf("update_channel requires a string")
	}
	if channel != UpdateChannelStable && channel != UpdateChannelNightly {
		return fmt.Errorf("update_channel must be stable or nightly")
	}
	return nil
}
