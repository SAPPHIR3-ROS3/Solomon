package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

const helperCheckInterval = 30 * time.Minute

type helperUpdateStatus struct {
	Phase           string `json:"phase"`
	Tag             string `json:"tag,omitempty"`
	CurrentRevision int    `json:"current_revision,omitempty"`
	LatestRevision  int    `json:"latest_revision,omitempty"`
	Downloaded      int64  `json:"downloaded"`
	Total           int64  `json:"total"`
	Automatic       bool   `json:"automatic"`
	AutoInstall     bool   `json:"auto_install,omitempty"`
	Error           string `json:"error,omitempty"`
}

type helperUpdateAPI struct {
	mu        sync.Mutex
	ctx       context.Context
	status    helperUpdateStatus
	release   install.Release
	staged    string
	checked   time.Time
	retryAt   time.Time
	attempted map[string]bool
	closed    bool
	check     func(context.Context) (install.Status, error)
	download  func(context.Context, install.Release, func(int64, int64)) (string, error)
	install   func(context.Context, string, install.Release) error
	automatic func() bool
}

func newHelperUpdateAPI(ctx context.Context) *helperUpdateAPI {
	return &helperUpdateAPI{
		ctx: ctx, status: helperUpdateStatus{Phase: "idle"}, attempted: map[string]bool{},
		check: install.Check, download: install.Download,
		install: func(ctx context.Context, staged string, release install.Release) error {
			return install.InstallStaged(ctx, staged, release, install.GraphicalElevation, io.Discard)
		},
		automatic: func() bool {
			cfg, err := config.Load()
			return err == nil && cfg.HelperAutoUpdate()
		},
	}
}

func (a *helperUpdateAPI) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	a.discardStaged()
}

func (a *helperUpdateAPI) discardStaged() {
	if a.staged != "" {
		_ = os.Remove(a.staged)
		a.staged = ""
	}
}

func (a *helperUpdateAPI) handle(w http.ResponseWriter, r *http.Request) {
	if !updateRequestAllowed(w, r) {
		return
	}
	automatic := a.automatic()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.status.Automatic = automatic
	if r.Method == http.MethodGet {
		if (a.status.Phase == "idle" || a.status.Phase == "available") && time.Since(a.checked) >= helperCheckInterval && time.Now().After(a.retryAt) {
			a.status.Phase = "checking"
			go a.refresh()
		}
		writeJSON(w, http.StatusOK, a.snapshot())
		return
	}
	var request struct {
		Action    string `json:"action"`
		Automatic bool   `json:"automatic"`
	}
	if err := decodeJSONBody(w, r, &request, 1024); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	switch request.Action {
	case "download":
		if a.status.Phase != "available" {
			writeAPIError(w, http.StatusConflict, errors.New("no helper update available to download"))
			return
		}
		a.startDownload()
	case "install":
		if a.status.Phase != "ready" || (request.Automatic && !a.snapshot().AutoInstall) {
			writeAPIError(w, http.StatusConflict, errors.New("helper update is not ready to install"))
			return
		}
		a.attempted[a.release.Digest] = true
		a.status.Phase, a.status.Error = "installing", ""
		go a.runInstall(a.staged, a.release)
	default:
		writeAPIError(w, http.StatusBadRequest, errors.New("unknown helper update action"))
		return
	}
	writeJSON(w, http.StatusAccepted, a.snapshot())
}

func (a *helperUpdateAPI) snapshot() helperUpdateStatus {
	status := a.status
	status.AutoInstall = status.Automatic && status.Phase == "ready" && !a.attempted[a.release.Digest]
	return status
}

func (a *helperUpdateAPI) refresh() {
	status, err := a.check(a.ctx)
	automatic := a.automatic()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.checked = time.Now()
	a.status.Phase, a.status.Automatic = "idle", automatic
	if err != nil {
		a.retryAt, _ = updater.RateLimitedUntil(err)
		logging.Log(logging.WARNING_LOG_LEVEL, "helper update check failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return
	}
	a.status.CurrentRevision = status.CurrentRevision
	if !status.UpdateAvailable {
		a.discardStaged()
		a.status.Error = ""
		return
	}
	if a.staged != "" && a.release.Digest == status.Release.Digest {
		a.status.Phase = "ready"
		return
	}
	a.discardStaged()
	a.release = status.Release
	a.status.Tag, a.status.LatestRevision = status.Tag, status.LatestRevision
	a.status.Phase = "available"
	if automatic {
		a.startDownload()
	}
}

func (a *helperUpdateAPI) startDownload() {
	a.status.Phase, a.status.Error = "downloading", ""
	a.status.Downloaded, a.status.Total = 0, 0
	go a.runDownload(a.release, nil)
}

func (a *helperUpdateAPI) runDownload(release install.Release, progress func(done, total int64)) {
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
	defer cancel()
	staged, err := a.download(ctx, release, func(done, total int64) {
		a.mu.Lock()
		a.status.Downloaded, a.status.Total = done, total
		a.mu.Unlock()
		if progress != nil {
			progress(done, total)
		}
	})
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		a.status.Phase, a.status.Error = "available", err.Error()
		return
	}
	if a.closed || a.release.Digest != release.Digest {
		_ = os.Remove(staged)
		return
	}
	a.discardStaged()
	a.staged = staged
	a.status.Phase = "ready"
}

// fetch downloads the helper of release tag, if the installed one is outdated,
// for an update of Solomon itself. It returns the label of the helper that is
// ready to install, or nothing: Solomon is updated without it then.
func (a *helperUpdateAPI) fetch(ctx context.Context, tag string, progress func(done, total int64)) string {
	status, err := a.check(ctx)
	if err != nil || !status.UpdateAvailable || status.Release.Tag != tag {
		if err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "helper check for the Solomon update failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		}
		return ""
	}
	a.mu.Lock()
	switch {
	case a.staged != "" && a.release.Digest == status.Release.Digest:
		a.mu.Unlock()
		return status.Release.Label()
	case a.status.Phase == "downloading" || a.status.Phase == "installing":
		a.mu.Unlock()
		return ""
	}
	a.discardStaged()
	a.checked, a.release = time.Now(), status.Release
	a.status.Tag, a.status.CurrentRevision, a.status.LatestRevision = status.Tag, status.CurrentRevision, status.LatestRevision
	a.status.Phase, a.status.Error = "downloading", ""
	a.status.Downloaded, a.status.Total = 0, 0
	a.mu.Unlock()
	a.runDownload(status.Release, progress)
	if !a.ready() {
		return ""
	}
	return status.Release.Label()
}

func (a *helperUpdateAPI) ready() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.status.Phase == "ready"
}

// installReady installs the downloaded helper and waits for the result, which
// is also in the helper status.
func (a *helperUpdateAPI) installReady() {
	a.mu.Lock()
	if a.status.Phase != "ready" {
		a.mu.Unlock()
		return
	}
	a.attempted[a.release.Digest] = true
	a.status.Phase, a.status.Error = "installing", ""
	staged, release := a.staged, a.release
	a.mu.Unlock()
	a.runInstall(staged, release)
}

func (a *helperUpdateAPI) runInstall(staged string, release install.Release) {
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
	defer cancel()
	err := a.install(ctx, staged, release)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		a.status.Phase, a.status.Error = "ready", err.Error()
		return
	}
	a.discardStaged()
	a.status.Phase, a.status.Error = "idle", ""
	a.status.CurrentRevision = release.Revision
	a.checked = time.Now()
	logging.Log(logging.INFO_LOG_LEVEL, "helper updated", logging.LogOptions{Params: map[string]any{"release": release.Label()}})
}
