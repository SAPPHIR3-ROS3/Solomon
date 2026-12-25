package commands

import (
	"errors"
	"fmt"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

var ErrRestartSolomon = errors.New("restart solomon")

func Update(d Deps) error {
	if d.CheckForUpdate == nil {
		PrintSystem(d.Out, "Update check unavailable")
		return nil
	}
	notice, err := d.CheckForUpdate(true)
	if printUpToDateIfCurrent(d, notice, err) {
		return nil
	}
	if err := clearTerminal(d); err != nil {
		return err
	}
	if d.PrintWelcomeBanner != nil {
		d.PrintWelcomeBanner()
	}
	printUpdateHints(d, notice)
	return nil
}

func AutoUpdate(d Deps, parts []string) error {
	if d.Cfg == nil {
		return fmt.Errorf("config not loaded")
	}
	if len(parts) >= 2 && strings.EqualFold(parts[1], "helper") {
		return helperAutoUpdate(d, parts[2:])
	}
	next := !d.Cfg.AutoUpdateEnabled()
	if len(parts) >= 2 {
		enabled, ok := parseSwitch(parts[1])
		if !ok {
			return fmt.Errorf("usage: /autoupdate [helper] [on|off]")
		}
		next = enabled
	}
	d.Cfg.AutoUpdate = &next
	if err := d.SaveCfg(); err != nil {
		return err
	}
	PrintSystemf(d.Out, "autoupdate: %s (saved to config.toml)", switchLabel(next))
	if d.Cfg.AutoUpgradeEnabled() {
		PrintSystem(d.Out, "When a newer release is detected, Solomon downloads and installs it.")
	} else if next {
		PrintSystem(d.Out, "When a newer release is detected, Solomon downloads it. Use /autoupgrade on to install it too.")
	} else {
		PrintSystem(d.Out, "Use /upgrade to install when an update is available.")
	}
	return nil
}

func Upgrade(d Deps) error {
	if d.CheckForUpgrade == nil && d.CheckForUpdate == nil {
		return fmt.Errorf("/upgrade unavailable")
	}
	var notice *updater.Notice
	var err error
	if d.CheckForUpgrade != nil {
		notice, err = d.CheckForUpgrade()
	} else {
		notice, err = d.CheckForUpdate(true)
	}
	if notice == nil && err == nil && d.CheckHelperUpdate != nil && d.InstallHelperUpdate != nil {
		label, helperErr := d.CheckHelperUpdate()
		if helperErr != nil {
			PrintSystemErr(d.Out, helperErr)
		} else if label != "" {
			PrintSystemf(d.Out, "Solomon is up to date (%s). Installing solomonh helper %s...", VersionString(), label)
			return d.InstallHelperUpdate()
		}
	}
	if printUpToDateIfCurrent(d, notice, err) {
		return nil
	}
	if d.InstallUpdate == nil {
		return fmt.Errorf("/upgrade install unavailable")
	}
	if cmd, err := updater.InstallCommand(notice.Latest); err == nil {
		PrintSystemf(d.Out, "Installing %s: %s", notice.Latest, cmd)
	} else {
		PrintSystemf(d.Out, "Installing %s...", notice.Latest)
	}
	err = d.InstallUpdate(notice.Latest)
	if errors.Is(err, updater.ErrRestartScheduled) {
		return ErrRestartSolomon
	}
	if err != nil {
		PrintSystem(d.Out, updater.InstallFallbackMessage(notice.Latest))
	}
	return err
}

func printUpToDateIfCurrent(d Deps, notice *updater.Notice, err error) bool {
	if notice != nil {
		return false
	}
	if err != nil {
		PrintSystemErr(d.Out, err)
		return true
	}
	PrintSystemf(d.Out, "Solomon is up to date (%s)", VersionString())
	return true
}

func printUpdateHints(d Deps, notice *updater.Notice) {
	PrintSystem(d.Out, "Use /autoupdate on|off to enable or disable automatic installs (config.toml).")
	if d.Cfg.AutoUpgradeEnabled() {
		PrintSystem(d.Out, "autoupdate is on — install runs in the background when a release is newer.")
		return
	}
	PrintSystem(d.Out, "Run /upgrade to install the available release.")
	if notice == nil {
		return
	}
	PrintSystem(d.Out, updater.InstallFallbackMessage(notice.Latest))
}

func helperAutoUpdate(d Deps, parts []string) error {
	next := !d.Cfg.HelperAutoUpdate()
	if len(parts) >= 1 {
		switch strings.ToLower(parts[0]) {
		case "on", "yes", "true", "1", "automatic":
			next = true
		case "off", "no", "false", "0", "manual":
			next = false
		default:
			return fmt.Errorf("usage: /autoupdate helper [on|off]")
		}
	}
	d.Cfg.HelperUpdate = "manual"
	if next {
		d.Cfg.HelperUpdate = "automatic"
	}
	if err := d.SaveCfg(); err != nil {
		return err
	}
	PrintSystemf(d.Out, "helper_update: %s (saved to config.toml)", d.Cfg.HelperUpdate)
	if next {
		PrintSystem(d.Out, "New signed solomonh revisions are installed at startup; administrator authorization is still required.")
	} else {
		PrintSystem(d.Out, "Use /upgrade to install a solomonh helper update when one is available.")
	}
	return nil
}
