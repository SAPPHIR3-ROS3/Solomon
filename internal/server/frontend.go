package server

import (
	"io/fs"
	"net/http"
	"strings"

	guibundle "github.com/SAPPHIR3-ROS3/Solomon/v2026/gui"
)

// productionFrontend serves built assets and lets React handle client-side routes.
func productionFrontend() http.Handler {
	assets := guibundle.Assets()
	files := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
