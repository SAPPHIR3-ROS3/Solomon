package webbridge

import (
	"context"
	"time"
)

// SetProxyCASourceForTest replaces where the persistent proxy CA comes from;
// nil restores solomonh. It also drops the cached intermediate.
func SetProxyCASourceForTest(source func(context.Context) ([]byte, error)) {
	persistentCA.mu.Lock()
	defer persistentCA.mu.Unlock()
	persistentCA.source, persistentCA.bundle, persistentCA.retry = source, nil, time.Time{}
}
