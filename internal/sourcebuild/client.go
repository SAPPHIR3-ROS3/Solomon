package sourcebuild

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
)

// ErrDaemonUnavailable reports that no local daemon answered the request.
var ErrDaemonUnavailable = errors.New("no running Solomon daemon")

// Request asks the running daemon to start a rebuild. The daemon launches the
// coordinator, so the request also works from inside a Solomon terminal.
// An empty Root reuses the last rebuilt checkout.
func Request(ctx context.Context, options Options) (Status, error) {
	return daemonRequest(ctx, http.MethodPost, map[string]any{"directory": options.Root, "wait_idle": options.WaitIdle, "trigger": options.Trigger})
}

// Start requests a rebuild from the daemon and launches the coordinator
// directly when no daemon, or one without rebuild support, is running.
func Start(ctx context.Context, options Options) (Status, error) {
	status, err := Request(ctx, options)
	if !errors.Is(err, ErrDaemonUnavailable) {
		return status, err
	}
	if options.Root == "" {
		previous, loadErr := LoadStatus()
		if loadErr != nil {
			return Status{}, loadErr
		}
		options.Root = previous.Root
	}
	if options.Root == "" {
		return Status{}, errors.New("run this inside a Solomon source checkout or pass its directory")
	}
	return Launch(options)
}

// RequestStatus reads the latest rebuild through the running daemon.
func RequestStatus(ctx context.Context) (Status, error) {
	return daemonRequest(ctx, http.MethodGet, nil)
}

func daemonRequest(ctx context.Context, method string, body any) (Status, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var status Status
	err := daemon.JSON(ctx, method, "/__solomon/rebuild", body, &status)
	var refusal *daemon.Refusal
	switch {
	case errors.As(err, &refusal):
		decodeErr := json.Unmarshal(refusal.Body, &status)
		switch {
		case refusal.Status == http.StatusNotFound || refusal.Status == http.StatusMethodNotAllowed:
			// A daemon installed before source rebuilds existed.
			return Status{}, fmt.Errorf("%w: the running daemon does not support rebuilds", ErrDaemonUnavailable)
		case refusal.Status == http.StatusConflict && decodeErr == nil:
			return status, ErrRunning
		}
		return Status{}, fmt.Errorf("rebuild request: %w", err)
	case err != nil:
		return Status{}, fmt.Errorf("%w: %v", ErrDaemonUnavailable, err)
	case status.Phase == "":
		// An older daemon may answer unknown routes with its web interface.
		return Status{}, fmt.Errorf("%w: the running daemon does not support rebuilds", ErrDaemonUnavailable)
	}
	return status, nil
}
