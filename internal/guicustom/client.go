// Package guicustom lets chat tools configure the daemon without importing its
// runtime (which itself executes chat tools).
package guicustom

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
)

func Request(ctx context.Context, mode, directory string) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 11*time.Minute)
	defer cancel()
	method, body := http.MethodPost, any(map[string]string{"mode": mode, "directory": directory})
	if mode == "status" {
		method, body = http.MethodGet, nil
	}
	var result map[string]any
	if err := daemon.JSON(ctx, method, "/__solomon/development", body, &result); err != nil {
		return nil, fmt.Errorf("GUI customization: %w", err)
	}
	result["restart_required"] = false
	result["next_step"] = "Edit the returned dev_directory sources using the file tools. Vite applies changes through hot reload. Do not stop or restart the daemon."
	if mode == "normal" {
		result["next_step"] = "Bundled interface restored. Custom sources are preserved; reload the interface when ready."
	}
	return result, nil
}
