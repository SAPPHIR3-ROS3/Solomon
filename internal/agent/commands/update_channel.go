package commands

import (
	"fmt"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func AutoUpgrade(d Deps, parts []string) error {
	if d.Cfg == nil {
		return fmt.Errorf("config not loaded")
	}
	next := d.Cfg.AutoUpgrade != nil && !*d.Cfg.AutoUpgrade
	if len(parts) >= 2 {
		enabled, ok := parseSwitch(parts[1])
		if !ok || len(parts) > 2 {
			return fmt.Errorf("usage: /autoupgrade [on|off]")
		}
		next = enabled
	}
	d.Cfg.AutoUpgrade = &next
	if err := d.SaveCfg(); err != nil {
		return err
	}
	PrintSystemf(d.Out, "autoupgrade: %s (saved to config.toml)", switchLabel(next))
	switch {
	case next && !d.Cfg.AutoUpdateEnabled():
		PrintSystem(d.Out, "It takes effect once automatic updates are on: /autoupdate on")
	case next:
		PrintSystem(d.Out, "Downloaded releases are installed by themselves when no chat or terminal is active.")
	default:
		PrintSystem(d.Out, "Downloaded releases wait for /upgrade or the Restart to update button.")
	}
	return nil
}

func Nightly(d Deps, parts []string) error {
	if d.Cfg == nil {
		return fmt.Errorf("config not loaded")
	}
	if len(parts) < 2 {
		PrintSystemf(d.Out, "update channel: %s", d.Cfg.EffectiveUpdateChannel())
		return nil
	}
	enabled, ok := parseSwitch(parts[1])
	if !ok || len(parts) > 2 {
		return fmt.Errorf("usage: /nightly [on|off]")
	}
	d.Cfg.UpdateChannel = NightlyChannel(enabled)
	if err := d.SaveCfg(); err != nil {
		return err
	}
	PrintSystemf(d.Out, "update channel: %s (saved to config.toml)", d.Cfg.UpdateChannel)
	if !enabled {
		PrintSystem(d.Out, NightlyOffMessage)
		return nil
	}
	if d.CheckForUpgrade == nil {
		return nil
	}
	notice, err := d.CheckForUpgrade()
	if err != nil {
		return err
	}
	if notice == nil || !updater.IsNightlyTag(notice.Latest) {
		PrintSystem(d.Out, NightlyNoneMessage)
		return nil
	}
	return Upgrade(d)
}

const (
	NightlyOffMessage  = "The installed build stays until a newer stable release is published."
	NightlyNoneMessage = "No newer nightly is available yet; the next one will be offered as an update."
)

func NightlyChannel(enabled bool) string {
	if enabled {
		return config.UpdateChannelNightly
	}
	return config.UpdateChannelStable
}

func ParseSwitch(value string) (enabled, ok bool) { return parseSwitch(value) }

func parseSwitch(value string) (enabled, ok bool) {
	switch strings.ToLower(value) {
	case "on", "yes", "true", "1":
		return true, true
	case "off", "no", "false", "0":
		return false, true
	}
	return false, false
}

func switchLabel(enabled bool) string {
	if enabled {
		return "on"
	}
	return "off"
}
