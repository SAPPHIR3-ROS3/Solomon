package server

import (
	"net/http"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/licenses"
)

func handleLicenses(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(licenses.Raw())
}
