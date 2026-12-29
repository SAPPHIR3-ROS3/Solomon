package server

import (
	"context"
	"io/fs"
	"net/http"
	"os/exec"
	"strings"

	guibundle "github.com/SAPPHIR3-ROS3/Solomon/v2026/gui"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

// The pattern allows every address: the header only turns WebRTC off, also in
// the widgets, which inherit it. A malformed pattern would block the interface.
const connectionAllowlist = `("*://*:*/*");webrtc=block;redirects=allow`

// productionFrontend serves built assets and lets React handle client-side routes.
func productionFrontend() http.Handler {
	assets := guibundle.Assets()
	files := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Connection-Allowlist", connectionAllowlist)
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		if _, err := fs.Stat(assets, path); err != nil {
			// Missing static files must not receive HTML (especially old JS bundles).
			if strings.Contains(path, ".") || strings.HasPrefix(path, "assets/") {
				w.Header().Set("Cache-Control", "no-store")
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-cache")
			copy := r.Clone(r.Context())
			copy.URL.Path = "/"
			files.ServeHTTP(w, copy)
			return
		}
		if path == "manifest.webmanifest" {
			w.Header().Set("Content-Type", "application/manifest+json")
		}
		w.Header().Set("Cache-Control", frontendCacheControl(path))
		files.ServeHTTP(w, r)
	})
}

func frontendCacheControl(path string) string {
	if strings.HasPrefix(path, "assets/") {
		return "public, max-age=31536000, immutable"
	}
	if path == "index.html" {
		return "no-cache"
	}
	return "public, max-age=86400"
}

// startingFrontend holds page requests until the development server answers,
// so the daemon and its API are available while Vite is still starting.
type startingFrontend struct {
	ready chan struct{}
	err   error
	next  http.Handler
}

func (s *startingFrontend) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	select {
	case <-s.ready:
	case <-r.Context().Done():
		return
	}
	if s.err != nil {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, s.err.Error(), http.StatusServiceUnavailable)
		return
	}
	s.next.ServeHTTP(w, r)
}

func (d *developmentFrontend) startingHandler() *startingFrontend {
	d.mu.RLock()
	defer d.mu.RUnlock()
	starting, _ := d.handler.(*startingFrontend)
	return starting
}

func (d *developmentFrontend) isStarting() bool {
	starting := d.startingHandler()
	if starting == nil {
		return false
	}
	select {
	case <-starting.ready:
		return false
	default:
		return true
	}
}

func (d *developmentFrontend) finishStarting(ctx context.Context, starting *startingFrontend, process *exec.Cmd, viteURL string) {
	err := awaitVite(ctx, viteURL, process)
	if err != nil && ctx.Err() == nil {
		logging.Diagnostic("development frontend failed to start", map[string]any{"error": err.Error()})
		d.mu.Lock()
		if d.process == process {
			d.process, d.state.Vite = nil, "stopped"
		}
		d.mu.Unlock()
	}
	starting.err = err
	close(starting.ready)
}

func (d *developmentFrontend) awaitStarting(ctx context.Context) error {
	starting := d.startingHandler()
	if starting == nil {
		return nil
	}
	select {
	case <-starting.ready:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
