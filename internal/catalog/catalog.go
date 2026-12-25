// Package catalog is the one list of the models that the configured providers
// offer. The daemon discovers and caches it; a process that is not the daemon
// sets Remote and reads the daemon's list.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

var Remote func(ctx context.Context, providers []string, refresh bool) ([]Provider, error)

type discovery struct {
	done     chan struct{}
	provider Provider
	at       time.Time
}

var cache struct {
	sync.Mutex
	entries map[string]*discovery
}

func Invalidate() {
	cache.Lock()
	cache.entries = nil
	cache.Unlock()
}

// Load returns the models of providers, in the same order. A provider that
// cannot be reached has its Error set and its recent models.
func Load(ctx context.Context, cfg *config.Root, providers []config.Provider, refresh bool) ([]Provider, error) {
	if len(providers) == 0 {
		return []Provider{}, nil
	}
	if Remote != nil {
		return loadRemote(ctx, providers, refresh)
	}
	return Discover(ctx, cfg, providers, refresh)
}

// Discover is Load for the daemon, which asks the providers. The ones that do
// not answer before ctx ends have their Error set.
func Discover(ctx context.Context, cfg *config.Root, providers []config.Provider, refresh bool) ([]Provider, error) {
	pending := make([]*discovery, len(providers))
	for i, provider := range providers {
		pending[i] = start(cfg, provider, refresh)
	}
	result := make([]Provider, len(providers))
	for i, entry := range pending {
		select {
		case <-entry.done:
			result[i] = entry.provider
		case <-ctx.Done():
			result[i] = Provider{Provider: providers[i].Name, Error: ctx.Err().Error()}
		}
	}
	return result, nil
}

// Models lists the models of one provider.
func Models(ctx context.Context, cfg *config.Root, provider *config.Provider) ([]string, error) {
	if provider == nil {
		return nil, errors.New("provider is nil")
	}
	found, err := Load(ctx, cfg, []config.Provider{*provider}, false)
	if err != nil {
		return nil, err
	}
	if found[0].Error != "" {
		return nil, errors.New(found[0].Error)
	}
	return found[0].Models, nil
}

func start(cfg *config.Root, provider config.Provider, refresh bool) *discovery {
	key := cacheKey(provider)
	cache.Lock()
	defer cache.Unlock()
	if entry := cache.entries[key]; entry != nil {
		if entry.at.IsZero() || !refresh && time.Since(entry.at) < entry.lifetime() {
			return entry
		}
	}
	if cache.entries == nil {
		cache.entries = map[string]*discovery{}
	}
	entry := &discovery{done: make(chan struct{})}
	cache.entries[key] = entry
	source := detached(cfg)
	go func() {
		found := discover(source, provider)
		cache.Lock()
		entry.provider, entry.at = found, time.Now()
		cache.Unlock()
		close(entry.done)
	}()
	return entry
}

func (d *discovery) lifetime() time.Duration {
	if d.provider.Error != "" {
		return failedLifetime
	}
	return lifetime
}

func cacheKey(p config.Provider) string {
	return strings.Join([]string{p.Name, p.BaseURL, string(p.EffectiveAuthKind()), p.EffectiveAPIProtocol(), p.APIKey, p.OAuthAccountID, p.SecretProblem}, "\x00")
}

func loadRemote(ctx context.Context, providers []config.Provider, refresh bool) ([]Provider, error) {
	names := make([]string, len(providers))
	for i, provider := range providers {
		names[i] = provider.Name
	}
	found, err := Remote(ctx, names, refresh)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]Provider, len(found))
	for _, provider := range found {
		byName[provider.Provider] = provider
	}
	result := make([]Provider, len(providers))
	for i := range providers {
		provider, ok := byName[providers[i].Name]
		if !ok {
			provider = Provider{Provider: providers[i].Name, Error: fmt.Sprintf("provider %q is not in the saved configuration", providers[i].Name)}
		}
		provider.adopt(&providers[i])
		result[i] = provider
	}
	return result, nil
}
