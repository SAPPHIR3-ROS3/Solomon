package test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support/delivery"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support/launcher"
)

func reportService(t *testing.T, answer func(attempt int64) int) *atomic.Int64 {
	t.Helper()
	attempts := &atomic.Int64{}
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(answer(attempts.Add(1)))
	}))
	t.Cleanup(remote.Close)
	t.Cleanup(delivery.SetDestinationForTest(remote.URL))
	return attempts
}

func savedReports(t *testing.T, home string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(home, "reports", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func ageReports(t *testing.T, files []string, age time.Duration) {
	t.Helper()
	for _, file := range files {
		at := time.Now().Add(-age)
		if err := os.Chtimes(file, at, at); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReportIsSentAgainAfterATemporaryFailure(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	attempts := reportService(t, func(attempt int64) int {
		if attempt == 1 {
			return http.StatusInternalServerError
		}
		return http.StatusCreated
	})
	outcome, err := delivery.Deliver(context.Background(), []byte("{}"))
	if err != nil || outcome.Saved || attempts.Load() != 2 {
		t.Fatalf("%+v %v after %d attempts", outcome, err, attempts.Load())
	}
	if _, err := os.Stat(filepath.Join(home, "reports")); !os.IsNotExist(err) {
		t.Fatalf("a sent report was kept: %v", err)
	}
}

func TestUndeliveredReportIsSavedAndSentLater(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	var available atomic.Bool
	attempts := reportService(t, func(int64) int {
		if available.Load() {
			return http.StatusCreated
		}
		return http.StatusServiceUnavailable
	})
	ctx := context.Background()
	outcome, err := delivery.Deliver(ctx, []byte(`{"note":"kept"}`))
	if err != nil || !outcome.Saved || outcome.Reason == nil {
		t.Fatalf("%+v %v", outcome, err)
	}
	files := savedReports(t, home)
	if len(files) != 1 {
		t.Fatalf("saved %v", files)
	}
	available.Store(true)
	before := attempts.Load()
	if sent := delivery.Flush(ctx); sent != 0 || attempts.Load() != before {
		t.Fatalf("a report that may still be in transit was sent again: %d", sent)
	}
	ageReports(t, files, time.Hour)
	if sent := delivery.Flush(ctx); sent != 1 {
		t.Fatalf("sent %d", sent)
	}
	if _, err := os.Stat(filepath.Join(home, "reports")); !os.IsNotExist(err) {
		t.Fatalf("empty folder kept: %v", err)
	}
}

func TestSavedReportsAreBounded(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	reportService(t, func(int64) int { return http.StatusServiceUnavailable })
	ctx := context.Background()
	for range 25 {
		if _, err := delivery.Deliver(ctx, []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}
	files := savedReports(t, home)
	if len(files) != 20 {
		t.Fatalf("%d saved", len(files))
	}
	ageReports(t, files, 40*24*time.Hour)
	delivery.Flush(ctx)
	if left := savedReports(t, home); len(left) != 0 {
		t.Fatalf("%d expired reports kept", len(left))
	}
}

func TestReportIsBuiltFromADamagedInstallation(t *testing.T) {
	line := "[2026-12-28T00:00:00Z][ERROR][a.go:1][main] "
	for name, damage := range map[string]func(t *testing.T, home string){
		"config": func(t *testing.T, home string) { writeReportFile(t, filepath.Join(home, "config.toml"), "\x00\xff[[[") },
		"database": func(t *testing.T, home string) {
			writeReportFile(t, filepath.Join(home, "logs.db"), strings.Repeat("broken", 2000))
		},
		"logs folder is a file": func(t *testing.T, home string) { writeReportFile(t, filepath.Join(home, "logs"), "x") },
		"endless line": func(t *testing.T, home string) {
			writeReportFile(t, filepath.Join(home, "logs", "2026-12-28.log"), line+strings.Repeat("x", 3<<20)+"\n"+line+"after the long line\n")
		},
		"unreadable log": func(t *testing.T, home string) {
			if err := os.MkdirAll(filepath.Join(home, "logs", "2026-12-28.log"), 0o700); err != nil {
				t.Fatal(err)
			}
			writeReportFile(t, filepath.Join(home, "logs", "2026-12-27.log"), line+"readable log\n")
		},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			setSolomonHome(t, home)
			damage(t, home)
			payload, err := support.Build(context.Background(), "note", nil)
			if err != nil {
				t.Fatal(err)
			}
			var report map[string]string
			if err := json.Unmarshal(payload, &report); err != nil || len(payload) > logging.ReportByteLimit {
				t.Fatalf("%d bytes: %v", len(payload), err)
			}
			want := map[string]string{"endless line": "after the long line", "unreadable log": "readable log", "database": "unreadable", "logs folder is a file": "unreadable"}[name]
			if !strings.Contains(report["logs"], want) || !strings.Contains(report["logs"], "[support] report collected") {
				t.Fatalf("missing %q in %.600s", want, report["logs"])
			}
		})
	}
}

func writeReportFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReportAPIWorksWithoutItsExecutable(t *testing.T) {
	defer server.SetSupportExecutableForTest(filepath.Join(t.TempDir(), "replaced-by-an-update"))()
	var failure error
	server.SetReportSubmitter(func(_ context.Context, request launcher.Request) (bool, error) {
		if request.Note != "hello" || len(request.ClientErrors) != 30 {
			t.Errorf("request %+v", request)
		}
		return true, failure
	})
	defer server.SetReportSubmitter(nil)
	body, err := json.Marshal(launcher.Request{Note: "hello", ClientErrors: strings.Split(strings.Repeat(strings.Repeat("<", 500)+"\n", 29)+"last", "\n")})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		err  error
		code int
		want string
	}{{nil, http.StatusOK, `"saved":true`}, {errors.New("nowhere to save"), http.StatusBadGateway, "nowhere to save"}} {
		failure = tc.err
		response := httptest.NewRecorder()
		server.ReportHandlerForTest()(response, httptest.NewRequest(http.MethodPost, "/__solomon/report", strings.NewReader(string(body))))
		if response.Code != tc.code || !strings.Contains(response.Body.String(), tc.want) {
			t.Fatalf("%d %s", response.Code, response.Body.String())
		}
	}
}
