package test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func TestGUIUpdateIncludesOutdatedHelper(t *testing.T) {
	release, _ := install.ParseRelease(solomonhTag, solomonhManifest(), "linux", "amd64")
	for _, tc := range []struct {
		name      string
		available bool
		latest    string
		refused   error
		installs  int
	}{
		{"outdated helper", true, solomonhTag, nil, 1},
		{"refused authorization", true, solomonhTag, errors.New("cancelled by the user"), 1},
		{"current helper", false, solomonhTag, nil, 0},
		{"helper of another release", true, "v2026.1215.0", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &solomonhUpdateFake{release: release, available: tc.available, fail: tc.refused}
			helper := newSolomonhUpdateAPI(t, fake)
			api := serverruntime.NewUpdateAPIForTest(context.Background(), serverruntime.State{Version: "v2026.1201.0"})
			api.SetHelper(helper)
			api.SetCheck(func(context.Context) updater.CheckResult {
				return updater.CheckResult{LatestTag: tc.latest, Newer: true}
			})
			api.SetPrepare(func(_ context.Context, _ string, progress io.Writer) (string, string, error) {
				progress.(interface{ DownloadProgress(done, total int64) }).DownloadProgress(100, 100)
				return "staged", "target", nil
			})
			launched := make(chan int, 1)
			api.SetLaunch(func(string, string, string) error {
				fake.mu.Lock()
				defer fake.mu.Unlock()
				launched <- len(fake.installs)
				return nil
			})
			updateRequest(api, http.MethodGet, "")
			waitUpdatePhase(t, api, "available")
			updateRequest(api, http.MethodPost, `{"action":"download"}`)
			waitUpdatePhase(t, api, "ready")
			var status struct {
				Downloaded, Total int64
				Helper            string
			}
			if err := json.Unmarshal(updateRequest(api, http.MethodGet, "").Body.Bytes(), &status); err != nil {
				t.Fatal(err)
			}
			want := struct {
				downloaded, total int64
				helper            string
			}{100, 100, ""}
			if tc.installs > 0 {
				want.downloaded, want.total, want.helper = 105, 110, release.Label()
			}
			if status.Downloaded != want.downloaded || status.Total != want.total || status.Helper != want.helper {
				t.Fatalf("status %+v, want %+v", status, want)
			}
			if w := updateRequest(api, http.MethodPost, `{"action":"install"}`); w.Code != http.StatusAccepted {
				t.Fatal(w.Code)
			}
			// Solomon restarts after the helper, also without it.
			select {
			case before := <-launched:
				if before != tc.installs {
					t.Fatalf("%d helper installs before the restart, want %d", before, tc.installs)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("Solomon was not updated")
			}
			waitUpdatePhase(t, api, "restarting")
		})
	}
}
