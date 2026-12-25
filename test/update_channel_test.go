package test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func writeUpdateConfig(t *testing.T, content string) string {
	t.Helper()
	home := t.TempDir()
	setSolomonHome(t, home)
	path := filepath.Join(home, "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func serveReleases(t *testing.T, stable, list string) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			_ = json.NewEncoder(w).Encode(map[string]string{"tag_name": stable})
			return
		}
		_, _ = w.Write([]byte(list))
	}))
	t.Cleanup(server.Close)
	t.Cleanup(updater.SetLatestReleaseAPIURL(server.URL + "/latest"))
	t.Cleanup(updater.SetReleaseListAPIURL(server.URL + "/list"))
}

func TestNightlyVersionOrder(t *testing.T) {
	for _, tc := range []struct {
		latest, current string
		newer           bool
	}{
		{"nightly-2026-12-25", "nightly-2026-12-24", true},
		{"nightly-2026-12-25", "nightly-2026-12-25", false},
		{"nightly-2026-12-25", "v2026.1215.0", true},
		{"nightly-2027-01-01", "v2026.1231.4", true},
		{"v2026.1225.0", "nightly-2026-12-25", true},
		{"v2026.1215.0", "nightly-2026-12-25", false},
		{"nightly-2026-12-25", "v2026.1225.0", false},
	} {
		if got := updater.IsNewerRelease(tc.latest, tc.current); got != tc.newer {
			t.Errorf("IsNewerRelease(%q, %q) = %v", tc.latest, tc.current, got)
		}
	}
	for _, tag := range []string{"nightly", "nightly-2026-13-01", "nightly-2026-12-25/..", "xnightly-2026-12-25"} {
		if updater.IsNightlyTag(tag) || updater.IsReleaseTag(tag) {
			t.Errorf("accepted %q", tag)
		}
	}
	if !updater.IsReleaseTag("nightly-2026-12-25") || updater.IsDevelopmentVersion("nightly-2026-12-25") {
		t.Fatal("nightly is not a published release")
	}
}

func TestUpdateCheckFollowsChannel(t *testing.T) {
	const list = `[
		{"tag_name":"nightly-2026-12-26","prerelease":true,"draft":true},
		{"tag_name":"v2026.1226.0","prerelease":true},
		{"tag_name":"nightly-2026-12-24","prerelease":true},
		{"tag_name":"nightly-2026-12-25","prerelease":true},
		{"tag_name":"v2026.1215.0"}]`
	for _, tc := range []struct{ name, config, list, want string }{
		{"default", "", list, "v2026.1215.0"},
		{"stable", "update_channel='stable'\n", list, "v2026.1215.0"},
		{"nightly", "update_channel='nightly'\n", list, "nightly-2026-12-25"},
		{"newer stable", "update_channel='nightly'\n", `[{"tag_name":"v2026.1225.0"},{"tag_name":"nightly-2026-12-25","prerelease":true}]`, "v2026.1225.0"},
		{"no nightly", "update_channel='nightly'\n", `[]`, "v2026.1215.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeUpdateConfig(t, tc.config)
			serveReleases(t, "v2026.1215.0", tc.list)
			result := updater.Check(context.Background(), "v2026.1201.0")
			if result.Err != nil || result.LatestTag != tc.want || !result.Newer {
				t.Fatalf("%+v", result)
			}
		})
	}
	writeUpdateConfig(t, "update_channel='stable'\n")
	serveReleases(t, "v2026.1215.0", list)
	if result := updater.Check(context.Background(), "nightly-2026-12-25"); result.Err != nil || result.Newer {
		t.Fatalf("leaving nightly offered an older stable: %+v", result)
	}
}

func TestUpdateSettingsDefaultsAndGUIPersistence(t *testing.T) {
	path := writeUpdateConfig(t, "user_name='Fixture'\n")
	if got := config.ReadUpdateSettings(); got != (config.UpdateSettings{Channel: "stable"}) {
		t.Fatalf("%+v", got)
	}
	gui, err := config.UpdateGUIPreferences(config.GUISettingsPatch{Advanced: map[string]json.RawMessage{
		"update_channel": json.RawMessage(`"nightly"`), "autoupdate": json.RawMessage("true"),
	}})
	if err != nil || gui.Advanced["update_channel"] != "nightly" || gui.Advanced["autoupdate"] != true || gui.Advanced["autoupgrade"] != true {
		t.Fatal(err, gui.Advanced)
	}
	if got := config.ReadUpdateSettings(); got != (config.UpdateSettings{Channel: "nightly", AutoUpdate: true, AutoUpgrade: true}) {
		t.Fatalf("%+v", got)
	}
	if _, err := config.UpdateGUIPreferences(config.GUISettingsPatch{Advanced: map[string]json.RawMessage{"autoupgrade": json.RawMessage("false")}}); err != nil {
		t.Fatal(err)
	}
	if got := config.ReadUpdateSettings(); got.AutoUpgrade || !got.AutoUpdate {
		t.Fatalf("%+v", got)
	}
	if guiConfigDocument(t, path)["user_name"] != "Fixture" {
		t.Fatal("unrelated setting changed")
	}
	for key, raw := range map[string]string{"update_channel": `"beta"`, "autoupdate": "null", "autoupgrade": `"on"`} {
		if _, err := config.UpdateGUIPreferences(config.GUISettingsPatch{Advanced: map[string]json.RawMessage{key: json.RawMessage(raw)}}); err == nil {
			t.Errorf("accepted %s=%s", key, raw)
		}
	}
}

func TestNightlyCommandInstallsOnlyNightlies(t *testing.T) {
	for _, tc := range []struct {
		argument, latest, channel string
		installs                  int
	}{
		{"on", "nightly-2026-12-25", "nightly", 1},
		{"on", "v2026.1215.0", "nightly", 0},
		{"on", "", "nightly", 0},
		{"off", "v2026.1215.0", "stable", 0},
	} {
		installs := 0
		cfg := &config.Root{}
		err := commands.Nightly(commands.Deps{
			Out: &bytes.Buffer{}, Cfg: cfg, SaveCfg: func() error { return nil },
			CheckForUpgrade: func() (*updater.Notice, error) {
				if tc.latest == "" {
					return nil, nil
				}
				return &updater.Notice{Latest: tc.latest}, nil
			},
			InstallUpdate: func(string) error { installs++; return nil },
		}, []string{"nightly", tc.argument})
		if err != nil || installs != tc.installs || cfg.UpdateChannel != tc.channel {
			t.Fatalf("%+v: err=%v installs=%d channel=%s", tc, err, installs, cfg.UpdateChannel)
		}
	}
	if err := commands.Nightly(commands.Deps{Out: &bytes.Buffer{}, Cfg: &config.Root{}}, []string{"nightly", "maybe"}); err == nil {
		t.Fatal("accepted an unknown argument")
	}
}

func TestAutoUpgradeCommandKeepsAutoUpdateSeparate(t *testing.T) {
	enabled := true
	cfg := &config.Root{AutoUpdate: &enabled}
	if !cfg.AutoUpgradeEnabled() {
		t.Fatal("existing autoupdate no longer installs")
	}
	var out bytes.Buffer
	deps := commands.Deps{Out: &out, Cfg: cfg, SaveCfg: func() error { return nil }}
	if err := commands.AutoUpgrade(deps, []string{"autoupgrade", "off"}); err != nil || cfg.AutoUpgradeEnabled() || !cfg.AutoUpdateEnabled() {
		t.Fatal(err)
	}
	if err := commands.AutoUpgrade(deps, []string{"autoupgrade"}); err != nil || !cfg.AutoUpgradeEnabled() {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "autoupgrade: on") {
		t.Fatal(out.String())
	}
}
