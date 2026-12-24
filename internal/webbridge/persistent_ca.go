package webbridge

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/proxyca"
)

// renewBefore is how long before expiry a cached intermediate is replaced, so
// leaves signed by it stay valid through long commands.
const renewBefore = 2 * 24 * time.Hour

var persistentCA struct {
	mu     sync.Mutex
	bundle *proxyca.Bundle
	retry  time.Time
	failed string
	source func(context.Context) ([]byte, error)
}

func proxyCASource() func(context.Context) ([]byte, error) {
	if persistentCA.source != nil {
		return persistentCA.source
	}
	if runtime.GOOS != "windows" {
		return nil
	}
	return vault.Default().ProxyCA
}

// persistentProxyCA returns the intermediate that solomonh signs with the
// user's trusted root, or nil when only an ephemeral CA is possible: other
// platforms, CI, processes that are not the daemon solomonh launched.
func persistentProxyCA() *proxyca.Bundle {
	persistentCA.mu.Lock()
	defer persistentCA.mu.Unlock()
	now := time.Now()
	current := persistentCA.bundle
	if current != nil && current.Intermediate.NotAfter.Sub(now) > renewBefore {
		return current
	}
	if current != nil && !now.Before(current.Intermediate.NotAfter) {
		current = nil
	}
	source := proxyCASource()
	if source == nil || now.Before(persistentCA.retry) {
		return current
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	data, err := source(ctx)
	if err == nil {
		var bundle *proxyca.Bundle
		if bundle, err = proxyca.Decode(data); err == nil {
			persistentCA.bundle = bundle
			return bundle
		}
	}
	if errors.Is(err, vault.ErrDenied) {
		// Only the daemon solomonh launched may ask; that does not change.
		persistentCA.retry = now.Add(100 * 365 * 24 * time.Hour)
	} else {
		persistentCA.retry = now.Add(time.Minute)
		if err.Error() == persistentCA.failed {
			return current
		}
		persistentCA.failed = err.Error()
		logging.Log(logging.WARNING_LOG_LEVEL, "persistent proxy CA unavailable; using an ephemeral CA", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
	}
	return current
}
