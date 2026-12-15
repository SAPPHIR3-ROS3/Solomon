package sourcebuild

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

// ErrDaemonUnavailable reports that no local daemon answered the request.
var ErrDaemonUnavailable = errors.New("no running Solomon daemon")

// Request asks the running daemon to start a rebuild. The daemon launches the
// coordinator, so the request also works from inside a Solomon terminal.
// An empty Root reuses the last rebuilt checkout.
func Request(ctx context.Context, options Options) (Status, error) {
	body, _ := json.Marshal(map[string]any{"directory": options.Root, "wait_idle": options.WaitIdle, "trigger": options.Trigger})
	return daemonRequest(ctx, http.MethodPost, body)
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

func daemonRequest(ctx context.Context, method string, body []byte) (Status, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return Status{}, err
	}
	data, err := os.ReadFile(filepath.Join(home, "run", "server", "state.json"))
	if err != nil {
		return Status{}, fmt.Errorf("%w: %v", ErrDaemonUnavailable, err)
	}
	var state struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return Status{}, fmt.Errorf("%w: %v", ErrDaemonUnavailable, err)
	}
	address, err := url.Parse(state.URL)
	if err != nil || address.Scheme != "http" || address.Hostname() != "127.0.0.1" || address.User != nil {
		return Status{}, fmt.Errorf("%w: invalid local daemon address", ErrDaemonUnavailable)
	}
	request, err := http.NewRequestWithContext(ctx, method, state.URL+"/__solomon/rebuild", bytes.NewReader(body))
	if err != nil {
		return Status{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	client := &http.Client{Transport: networkhttp.NewDefaultTransport(), Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return Status{}, fmt.Errorf("%w: %v", ErrDaemonUnavailable, err)
	}
	defer response.Body.Close()
	data, err = io.ReadAll(io.LimitReader(response.Body, 256<<10))
	if err != nil {
		return Status{}, err
	}
	var status Status
	decodeErr := json.Unmarshal(data, &status)
	if response.StatusCode < 300 && (decodeErr != nil || status.Phase == "") {
		// An older daemon may answer unknown routes with its web interface.
		return Status{}, fmt.Errorf("%w: the running daemon does not support rebuilds", ErrDaemonUnavailable)
	}
	if response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusMethodNotAllowed {
		// A daemon installed before source rebuilds existed.
		return Status{}, fmt.Errorf("%w: the running daemon does not support rebuilds", ErrDaemonUnavailable)
	}
	if response.StatusCode == http.StatusConflict {
		return status, ErrRunning
	}
	if response.StatusCode >= 300 {
		message := status.Error
		if message == "" {
			message = string(bytes.TrimSpace(data))
		}
		return Status{}, fmt.Errorf("rebuild request: %s: %s", response.Status, message)
	}
	return status, nil
}
