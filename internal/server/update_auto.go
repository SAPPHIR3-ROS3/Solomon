package server

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

const (
	automaticUpdateTick     = 30 * time.Second
	automaticUpdateInterval = 30 * time.Minute
)

type updateAutomation struct {
	settings   func() config.UpdateSettings
	busy       func() bool
	wake       chan struct{}
	channel    string
	switching  bool
	recheck    bool
	downloadAt time.Time
}

func newUpdateAutomation() updateAutomation {
	settings := config.ReadUpdateSettings
	return updateAutomation{
		settings: settings, busy: func() bool { return false },
		wake: make(chan struct{}, 1), channel: settings().Channel,
	}
}

func (a *updateAPI) settingsChanged() {
	select {
	case a.automation.wake <- struct{}{}:
	default:
	}
}

func (a *updateAPI) automate() {
	ticker := time.NewTicker(automaticUpdateTick)
	defer ticker.Stop()
	for {
		a.advance()
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
		case <-a.automation.wake:
		}
	}
}

func (a *updateAPI) advance() {
	settings, busy := a.automation.settings(), a.automation.busy()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || a.ctx.Err() != nil {
		return
	}
	a.collectFailure()
	development := updater.IsDevelopmentVersion(a.status.Current)
	if settings.Channel != a.automation.channel {
		switch a.status.Phase {
		case "idle", "available", "ready":
			a.changeChannel(settings.Channel, development)
		default:
			return
		}
	}
	download := !development && (settings.AutoUpdate || a.automation.switching)
	install := !development && (settings.AutoUpgrade || a.automation.switching)
	switch a.status.Phase {
	case "idle", "available":
		due := a.automation.recheck || (download && time.Since(a.checked) >= automaticUpdateInterval)
		if due && time.Now().After(a.retryAt) {
			a.automation.recheck = false
			a.status.Phase = "checking"
			go a.refresh()
			return
		}
		if download && a.status.Phase == "available" && time.Now().After(a.automation.downloadAt) && !upgradeAttempted(a.status.Latest) {
			a.startDownload()
		}
	case "ready":
		if install && !busy && !upgradeAttempted(a.status.Latest) {
			a.installAutomatically()
		}
	}
}

func (a *updateAPI) changeChannel(channel string, development bool) {
	a.discardStaged()
	a.status.Phase, a.status.Latest, a.status.Helper, a.status.Error = "idle", "", "", ""
	a.automation.channel = channel
	a.automation.recheck = true
	a.automation.downloadAt = time.Time{}
	a.automation.switching = channel == config.UpdateChannelNightly && !development
}

func (a *updateAPI) installAutomatically() {
	a.automation.switching = false
	if err := recordUpgradeAttempt(a.status.Latest); err != nil {
		a.status.Error = err.Error()
		return
	}
	logging.Log(logging.INFO_LOG_LEVEL, "installing update automatically", logging.LogOptions{Params: map[string]any{"tag": a.status.Latest}})
	if err := a.launch(a.status.Latest, a.staged, a.target); err != nil {
		a.status.Error = err.Error()
		return
	}
	a.status.Phase, a.status.Error = "restarting", ""
}

func upgradeAttemptPath() (string, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "run", "auto-upgrade-attempt"), nil
}

func upgradeAttempted(tag string) bool {
	path, err := upgradeAttemptPath()
	if err != nil {
		return true
	}
	data, err := os.ReadFile(path)
	return err == nil && strings.TrimSpace(string(data)) == tag
}

func recordUpgradeAttempt(tag string) error {
	path, err := upgradeAttemptPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(tag), 0o600)
}
