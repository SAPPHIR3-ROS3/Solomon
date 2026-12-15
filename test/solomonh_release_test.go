package test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

const solomonhTag = "v2026.1214.0"

func solomonhDigest(c byte) string { return strings.Repeat(string(c), 64) }

func solomonhManifest() []byte {
	return []byte(strings.Join([]string{
		solomonhDigest('0') + "  solomon-" + solomonhTag + "-linux-amd64",
		solomonhDigest('1') + "  solomonh-" + solomonhTag + "-linux-amd64",
		solomonhDigest('5') + "  solomonh-" + solomonhTag + "-windows-amd64.exe",
		solomonhDigest('2') + "  solomonh-" + solomonhTag + "-r2-linux-amd64",
		solomonhDigest('3') + "  solomonh-" + solomonhTag + "-r3-linux-amd64",
		solomonhDigest('4') + "  solomonh-" + solomonhTag + "-r4-linux-arm64",
		solomonhDigest('6') + "  solomonh-" + solomonhTag + "-r1-linux-amd64",
		solomonhDigest('7') + "  solomonh-" + solomonhTag + "-rx-linux-amd64",
		solomonhDigest('8') + "  solomonh-v2026.1201.0-r9-linux-amd64",
		"short  solomonh-" + solomonhTag + "-r5-linux-amd64",
	}, "\n") + "\n")
}

func TestSolomonhReleaseSelectsNewestRevision(t *testing.T) {
	release, ok := install.ParseRelease(solomonhTag, solomonhManifest(), "linux", "amd64")
	if !ok || release.Revision != 3 || release.Digest != solomonhDigest('3') || release.Asset != install.AssetName(solomonhTag, 3, "linux", "amd64") {
		t.Fatalf("unexpected release: %+v", release)
	}
	if release.Label() != solomonhTag+" r3" {
		t.Fatalf("label %q", release.Label())
	}
	for digest, want := range map[string]int{solomonhDigest('1'): 1, solomonhDigest('2'): 2, solomonhDigest('3'): 3} {
		if got, ok := release.RevisionOf(digest); !ok || got != want {
			t.Fatalf("revision of %s = %d, %t", digest[:1], got, ok)
		}
	}
	for _, digest := range []string{solomonhDigest('0'), solomonhDigest('4'), solomonhDigest('6'), solomonhDigest('7'), solomonhDigest('8')} {
		if _, ok := release.RevisionOf(digest); ok {
			t.Fatalf("digest %s accepted", digest[:1])
		}
	}
	windows, ok := install.ParseRelease(solomonhTag, solomonhManifest(), "windows", "amd64")
	if !ok || windows.Revision != 1 || windows.Asset != "solomonh-"+solomonhTag+"-windows-amd64.exe" {
		t.Fatalf("unexpected windows release: %+v", windows)
	}
	if _, ok := install.ParseRelease(solomonhTag, solomonhManifest(), "darwin", "arm64"); ok {
		t.Fatal("missing platform resolved")
	}
}

type solomonhUpdateFake struct {
	mu        sync.Mutex
	release   install.Release
	available bool
	automatic bool
	installs  []string
	fail      error
}

func newSolomonhUpdateAPI(t *testing.T, fake *solomonhUpdateFake) *serverruntime.HelperUpdateAPIForTest {
	dir := t.TempDir()
	api := serverruntime.NewHelperUpdateAPIForTest(context.Background(),
		func(context.Context) (install.Status, error) {
			fake.mu.Lock()
			defer fake.mu.Unlock()
			return install.Status{Installed: true, Tag: fake.release.Tag, CurrentRevision: 1, LatestRevision: fake.release.Revision, UpdateAvailable: fake.available, Release: fake.release}, nil
		},
		func(_ context.Context, release install.Release, progress func(int64, int64)) (string, error) {
			progress(5, 10)
			path := filepath.Join(dir, release.Digest[:8])
			return path, os.WriteFile(path, []byte("helper"), 0o600)
		},
		func(_ context.Context, staged string, _ install.Release) error {
			fake.mu.Lock()
			defer fake.mu.Unlock()
			fake.installs = append(fake.installs, staged)
			return fake.fail
		},
		func() bool {
			fake.mu.Lock()
			defer fake.mu.Unlock()
			return fake.automatic
		})
	t.Cleanup(api.Close)
	return api
}

func solomonhRequest(api *serverruntime.HelperUpdateAPIForTest, method, body string) (*httptest.ResponseRecorder, map[string]any) {
	w := httptest.NewRecorder()
	api.ServeHTTP(w, httptest.NewRequest(method, "http://localhost/__solomon/helper-update", strings.NewReader(body)))
	status := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &status)
	return w, status
}

func waitSolomonhPhase(t *testing.T, api *serverruntime.HelperUpdateAPIForTest, phase string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if api.Phase() == phase {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("phase %q, want %q", api.Phase(), phase)
}

func TestSolomonhManualUpdateWaitsForUser(t *testing.T) {
	release, _ := install.ParseRelease(solomonhTag, solomonhManifest(), "linux", "amd64")
	fake := &solomonhUpdateFake{release: release, available: true}
	api := newSolomonhUpdateAPI(t, fake)
	solomonhRequest(api, http.MethodGet, "")
	waitSolomonhPhase(t, api, "available")
	if _, status := solomonhRequest(api, http.MethodGet, ""); status["latest_revision"] != float64(3) || status["automatic"] != false {
		t.Fatalf("unexpected status %v", status)
	}
	if w, _ := solomonhRequest(api, http.MethodPost, `{"action":"install"}`); w.Code != http.StatusConflict {
		t.Fatal("installed before download", w.Code)
	}
	if w, _ := solomonhRequest(api, http.MethodPost, `{"action":"download"}`); w.Code != http.StatusAccepted {
		t.Fatal(w.Code)
	}
	waitSolomonhPhase(t, api, "ready")
	if _, status := solomonhRequest(api, http.MethodGet, ""); status["auto_install"] == true {
		t.Fatal("manual mode offered an automatic install")
	}
	if w, _ := solomonhRequest(api, http.MethodPost, `{"action":"install","automatic":true}`); w.Code != http.StatusConflict {
		t.Fatal("manual mode accepted an automatic install", w.Code)
	}
	if w, _ := solomonhRequest(api, http.MethodPost, `{"action":"install"}`); w.Code != http.StatusAccepted {
		t.Fatal(w.Code)
	}
	waitSolomonhPhase(t, api, "idle")
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.installs) != 1 {
		t.Fatalf("installs %v", fake.installs)
	}
	if _, err := os.Stat(fake.installs[0]); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("staged helper kept after install")
	}
}

func TestSolomonhAutomaticUpdatePromptsOnce(t *testing.T) {
	release, _ := install.ParseRelease(solomonhTag, solomonhManifest(), "linux", "amd64")
	fake := &solomonhUpdateFake{release: release, available: true, automatic: true, fail: errors.New("authorization dismissed")}
	api := newSolomonhUpdateAPI(t, fake)
	solomonhRequest(api, http.MethodGet, "")
	waitSolomonhPhase(t, api, "ready")
	if _, status := solomonhRequest(api, http.MethodGet, ""); status["auto_install"] != true {
		t.Fatalf("automatic install not offered: %v", status)
	}
	if w, _ := solomonhRequest(api, http.MethodPost, `{"action":"install","automatic":true}`); w.Code != http.StatusAccepted {
		t.Fatal(w.Code)
	}
	waitSolomonhPhase(t, api, "ready")
	_, status := solomonhRequest(api, http.MethodGet, "")
	if status["auto_install"] == true || status["error"] != "authorization dismissed" {
		t.Fatalf("dismissed prompt repeats: %v", status)
	}
	if w, _ := solomonhRequest(api, http.MethodPost, `{"action":"install","automatic":true}`); w.Code != http.StatusConflict {
		t.Fatal("automatic install repeated", w.Code)
	}
	if w, _ := solomonhRequest(api, http.MethodPost, `{"action":"install"}`); w.Code != http.StatusAccepted {
		t.Fatal("manual retry refused", w.Code)
	}
	waitSolomonhPhase(t, api, "ready")
}

func TestSolomonhUpdateRejectsForeignOrigin(t *testing.T) {
	api := newSolomonhUpdateAPI(t, &solomonhUpdateFake{})
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "http://localhost/__solomon/helper-update", strings.NewReader(`{"action":"download"}`))
	r.Header.Set("Origin", "https://example.invalid")
	api.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
}

func TestSolomonhUpgradeInstallsHelperWhenSolomonIsCurrent(t *testing.T) {
	var out bytes.Buffer
	helperInstalled, solomonInstalled := false, false
	err := commands.Upgrade(commands.Deps{
		Out:                 &out,
		CheckForUpgrade:     func() (*updater.Notice, error) { return nil, nil },
		InstallUpdate:       func(string) error { solomonInstalled = true; return nil },
		CheckHelperUpdate:   func() (string, error) { return solomonhTag + " r2", nil },
		InstallHelperUpdate: func() error { helperInstalled = true; return nil },
	})
	if err != nil || !helperInstalled || solomonInstalled || !strings.Contains(out.String(), solomonhTag+" r2") {
		t.Fatal(err, helperInstalled, solomonInstalled, out.String())
	}
}

func TestSolomonhUpgradePrefersSolomonRelease(t *testing.T) {
	var out bytes.Buffer
	helperChecked := false
	err := commands.Upgrade(commands.Deps{
		Out:                 &out,
		CheckForUpgrade:     func() (*updater.Notice, error) { return &updater.Notice{Latest: "v2099.1.0"}, nil },
		InstallUpdate:       func(string) error { return nil },
		CheckHelperUpdate:   func() (string, error) { helperChecked = true; return "x", nil },
		InstallHelperUpdate: func() error { t.Fatal("helper installed before the Solomon release"); return nil },
	})
	if err != nil || helperChecked {
		t.Fatal(err, helperChecked)
	}
}

func TestSolomonhAutoUpdateSetting(t *testing.T) {
	var out bytes.Buffer
	cfg := &config.Root{}
	deps := commands.Deps{Out: &out, Cfg: cfg, SaveCfg: func() error { return nil }}
	if err := commands.AutoUpdate(deps, []string{"autoupdate", "helper", "on"}); err != nil || cfg.HelperUpdate != "automatic" || !cfg.HelperAutoUpdate() || cfg.AutoUpdate != nil {
		t.Fatal(err, cfg.HelperUpdate)
	}
	if err := commands.AutoUpdate(deps, []string{"autoupdate", "helper"}); err != nil || cfg.HelperUpdate != "manual" || cfg.EffectiveHelperUpdate() != "manual" {
		t.Fatal(err, cfg.HelperUpdate)
	}
	if err := commands.AutoUpdate(deps, []string{"autoupdate", "helper", "maybe"}); err == nil {
		t.Fatal("invalid helper mode accepted")
	}
}

func TestSolomonhUpdateGUISetting(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte("autoupdate=false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gui, err := config.UpdateGUIPreferences(config.GUISettingsPatch{Advanced: map[string]json.RawMessage{"helper_update": json.RawMessage(`"automatic"`)}})
	if err != nil || gui.Advanced["helper_update"] != "automatic" {
		t.Fatal(err, gui.Advanced["helper_update"])
	}
	cfg, err := config.Load()
	if err != nil || !cfg.HelperAutoUpdate() || cfg.AutoUpdateEnabled() {
		t.Fatal(err, cfg.HelperUpdate)
	}
	if _, err := config.UpdateGUIPreferences(config.GUISettingsPatch{Advanced: map[string]json.RawMessage{"helper_update": json.RawMessage(`"silent"`)}}); err == nil {
		t.Fatal("invalid helper update mode accepted")
	}
}

func TestSolomonhWithdrawnRevisionFallsBack(t *testing.T) {
	var kept []string
	for _, line := range strings.Split(string(solomonhManifest()), "\n") {
		if !strings.Contains(line, "-r3-") {
			kept = append(kept, line)
		}
	}
	release, ok := install.ParseRelease(solomonhTag, []byte(strings.Join(kept, "\n")), "linux", "amd64")
	if !ok || release.Revision != 2 || release.Digest != solomonhDigest('2') {
		t.Fatalf("unexpected release after withdrawal: %+v", release)
	}
	if _, ok := release.RevisionOf(solomonhDigest('3')); ok {
		t.Fatal("withdrawn revision still accepted")
	}
}

func TestSolomonhRateLimitDefersChecks(t *testing.T) {
	var checks atomic.Int32
	reset := time.Now().Add(time.Hour)
	api := serverruntime.NewHelperUpdateAPIForTest(context.Background(),
		func(context.Context) (install.Status, error) {
			checks.Add(1)
			return install.Status{}, &updater.RateLimitError{Reset: reset}
		}, nil, nil, func() bool { return false })
	t.Cleanup(api.Close)
	solomonhRequest(api, http.MethodGet, "")
	waitSolomonhPhase(t, api, "idle")
	api.ExpireCheckForTest()
	solomonhRequest(api, http.MethodGet, "")
	if api.Phase() != "idle" || checks.Load() != 1 {
		t.Fatalf("checked again before the reset: %d", checks.Load())
	}
}
