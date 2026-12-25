package test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon/release"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func TestTerminalUpgradeRunsInTheDaemon(t *testing.T) {
	const tag = "v2026.1215.0"
	setSolomonHome(t, t.TempDir())
	helper := newSolomonhUpdateAPI(t, &solomonhUpdateFake{})
	api := serverruntime.NewUpdateAPIForTest(context.Background(), serverruntime.State{Version: "v2026.1215.0-dev-f1ba29a"})
	api.SetHelper(helper)
	api.SetCheck(func(context.Context) updater.CheckResult { return updater.CheckResult{LatestTag: tag} })
	api.SetReplace(func(context.Context) updater.CheckResult {
		return updater.CheckResult{LatestTag: tag, Newer: true}
	})
	failed := errors.New("download interrupted")
	api.SetPrepare(func(context.Context, string, io.Writer) (string, string, error) { return "", "", failed })
	launched := []string{}
	api.SetLaunch(func(tag, staged, target string) error {
		launched = append(launched, tag+" "+staged+" "+target)
		return nil
	})
	mux := http.NewServeMux()
	mux.Handle("/__solomon/update", api)
	mux.Handle("/__solomon/helper-update", helper)
	server := httptest.NewServer(mux)
	defer server.Close()
	daemon.SetForTest(server.URL)
	t.Cleanup(func() { daemon.SetForTest("") })

	if status, err := release.Check(t.Context(), false); err != nil || status.Offered() {
		t.Fatalf("a development build of the release needs no update: %+v, %v", status, err)
	}
	if err := release.Upgrade(t.Context(), io.Discard); err == nil || len(launched) != 0 {
		t.Fatal("installed without an offer")
	}
	if status, err := release.Check(t.Context(), true); err != nil || !status.Offered() || status.Latest != tag {
		t.Fatalf("explicit check: %+v, %v", status, err)
	}
	if err := release.Upgrade(t.Context(), io.Discard); err == nil || !strings.Contains(err.Error(), failed.Error()) {
		t.Fatalf("failed download: %v", err)
	}
	api.SetPrepare(func(context.Context, string, io.Writer) (string, string, error) { return "staged", "target", nil })
	var out bytes.Buffer
	if err := release.Upgrade(t.Context(), &out); !errors.Is(err, updater.ErrRestartScheduled) {
		t.Fatalf("upgrade: %v %s", err, out.String())
	}
	if len(launched) != 1 || launched[0] != tag+" staged target" {
		t.Fatalf("launched %q", launched)
	}
}

func TestOnlyALocalTerminalInstallsTheHelperItself(t *testing.T) {
	offered, _ := install.ParseRelease(solomonhTag, solomonhManifest(), "linux", "amd64")
	fake := &solomonhUpdateFake{release: offered, available: true}
	api := newSolomonhUpdateAPI(t, fake)
	if w, status := solomonhRequest(api, http.MethodPost, `{"action":"check"}`); w.Code != http.StatusOK || status["phase"] != "available" {
		t.Fatal(w.Code, status)
	}
	solomonhRequest(api, http.MethodPost, `{"action":"download"}`)
	waitSolomonhPhase(t, api, "ready")
	api.SetLocalProcess(false)
	if w, status := solomonhRequest(api, http.MethodPost, `{"action":"claim"}`); w.Code != http.StatusForbidden || status["staged"] != nil {
		t.Fatal(w.Code, status)
	}
	api.SetLocalProcess(true)
	claim := func() string {
		t.Helper()
		w, status := solomonhRequest(api, http.MethodPost, `{"action":"claim"}`)
		staged, _ := status["staged"].(string)
		if w.Code != http.StatusOK || staged == "" || api.Phase() != "installing" {
			t.Fatal(w.Code, status)
		}
		return staged
	}
	staged := claim()
	if w, _ := solomonhRequest(api, http.MethodPost, `{"action":"install"}`); w.Code != http.StatusConflict {
		t.Fatal("two installations at once", w.Code)
	}
	if _, status := solomonhRequest(api, http.MethodPost, `{"action":"finish","error":"refused"}`); status["phase"] != "ready" || status["error"] != "refused" {
		t.Fatal(status)
	}
	if again := claim(); again != staged {
		t.Fatalf("claimed %q, then %q", staged, again)
	}
	if _, status := solomonhRequest(api, http.MethodPost, `{"action":"finish"}`); status["phase"] != "idle" {
		t.Fatal(status)
	}
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		t.Fatal("the installed download was not removed", err)
	}
	if w, _ := solomonhRequest(api, http.MethodPost, `{"action":"finish"}`); w.Code != http.StatusConflict || len(fake.installs) != 0 {
		t.Fatal(w.Code, fake.installs)
	}
}
