package test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

type automationFixture struct {
	api                        *serverruntime.UpdateAPIForTest
	settings                   config.UpdateSettings
	busy                       bool
	latest                     string
	checks, prepares, launches int
	launchError                error
}

func newAutomationFixture(t *testing.T, version string, settings config.UpdateSettings) *automationFixture {
	t.Helper()
	writeUpdateConfig(t, "update_channel='stable'\n")
	f := &automationFixture{settings: settings, latest: "v2026.1225.0"}
	f.restart(version)
	return f
}

func (f *automationFixture) restart(version string) {
	f.api = serverruntime.NewUpdateAPIForTest(context.Background(), serverruntime.State{Version: version})
	f.api.SetAutomation(func() config.UpdateSettings { return f.settings }, func() bool { return f.busy })
	f.api.SetCheck(func(context.Context) updater.CheckResult {
		f.checks++
		return updater.CheckResult{LatestTag: f.latest, Newer: updater.IsNewerRelease(f.latest, version)}
	})
	f.api.SetPrepare(func(context.Context, string, io.Writer) (string, string, error) {
		f.prepares++
		return "staged", "target", nil
	})
	f.api.SetLaunch(func(string, string, string) error { f.launches++; return f.launchError })
}

func TestAutoUpdateOffLeavesUpdatesToTheUser(t *testing.T) {
	f := newAutomationFixture(t, "v2026.1201.0", config.UpdateSettings{Channel: "stable"})
	f.api.Advance()
	if phase, _ := f.api.Status(); phase != "idle" || f.checks != 0 {
		t.Fatal(phase, f.checks)
	}
}

func TestAutoUpdateDownloadsWithoutInstalling(t *testing.T) {
	f := newAutomationFixture(t, "v2026.1201.0", config.UpdateSettings{Channel: "stable", AutoUpdate: true})
	f.api.Advance()
	waitUpdatePhase(t, f.api, "available")
	f.api.Advance()
	waitUpdatePhase(t, f.api, "ready")
	f.api.Advance()
	if phase, _ := f.api.Status(); phase != "ready" || f.launches != 0 || f.prepares != 1 {
		t.Fatal(phase, f.launches, f.prepares)
	}
}

func TestAutoUpgradeWaitsForActiveWorkAndRunsOnce(t *testing.T) {
	f := newAutomationFixture(t, "v2026.1201.0", config.UpdateSettings{Channel: "stable", AutoUpdate: true, AutoUpgrade: true})
	f.busy = true
	f.api.Advance()
	waitUpdatePhase(t, f.api, "available")
	f.api.Advance()
	waitUpdatePhase(t, f.api, "ready")
	f.api.Advance()
	if f.launches != 0 {
		t.Fatal("installed during active work")
	}
	f.busy, f.launchError = false, errors.New("cannot launch helper")
	f.api.Advance()
	f.api.Advance()
	if phase, message := f.api.Status(); f.launches != 1 || phase != "ready" || message != "cannot launch helper" {
		t.Fatal(f.launches, phase, message)
	}
	f.restart("v2026.1201.0")
	f.api.Advance()
	waitUpdatePhase(t, f.api, "available")
	f.api.Advance()
	if phase, _ := f.api.Status(); phase != "available" || f.launches != 1 || f.prepares != 1 {
		t.Fatal("a failed automatic upgrade was repeated after the restart")
	}
}

func TestAutoUpdateNeverReplacesDevelopmentBuilds(t *testing.T) {
	f := newAutomationFixture(t, "v2026.1201.0-dev-f1ba29a", config.UpdateSettings{Channel: "stable", AutoUpdate: true, AutoUpgrade: true})
	f.api.Advance()
	f.settings.Channel, f.latest = "nightly", "nightly-2026-12-25"
	f.api.Advance()
	waitUpdatePhase(t, f.api, "available")
	f.api.Advance()
	if f.prepares != 0 || f.launches != 0 {
		t.Fatal("development build replaced")
	}
}

func TestSelectingNightlyInstallsItOnceIdle(t *testing.T) {
	f := newAutomationFixture(t, "v2026.1201.0", config.UpdateSettings{Channel: "stable"})
	f.settings.Channel, f.latest = "nightly", "nightly-2026-12-25"
	f.api.Advance()
	waitUpdatePhase(t, f.api, "available")
	f.api.Advance()
	waitUpdatePhase(t, f.api, "ready")
	f.api.Advance()
	if phase, _ := f.api.Status(); phase != "restarting" || f.launches != 1 {
		t.Fatal(phase, f.launches)
	}
}

func TestSelectingNightlyWithoutNightliesOnlyOffersTheStable(t *testing.T) {
	f := newAutomationFixture(t, "v2026.1201.0", config.UpdateSettings{Channel: "stable"})
	f.settings.Channel = "nightly"
	f.api.Advance()
	waitUpdatePhase(t, f.api, "available")
	f.api.Advance()
	if phase, _ := f.api.Status(); phase != "available" || f.prepares != 0 {
		t.Fatal(phase, f.prepares)
	}
}

func TestReturningToStableDropsTheDownloadedNightly(t *testing.T) {
	f := newAutomationFixture(t, "nightly-2026-12-24", config.UpdateSettings{Channel: "stable"})
	f.api.SetStatus("ready", "nightly-2026-12-25", "staged")
	f.settings.Channel = "nightly"
	f.api.Advance()
	waitUpdatePhase(t, f.api, "available")
	f.api.SetStatus("ready", "nightly-2026-12-25", "staged")
	f.settings.Channel, f.latest = "stable", "v2026.1215.0"
	f.api.Advance()
	waitUpdatePhase(t, f.api, "idle")
	f.api.Advance()
	if f.launches != 0 || f.prepares != 0 {
		t.Fatal("returning to stable changed the installed build")
	}
}
