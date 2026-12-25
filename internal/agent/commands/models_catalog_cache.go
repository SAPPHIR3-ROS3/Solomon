package commands

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands/connect"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/catalog"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

type slashCatalogPrefetch struct {
	key          string
	done         chan struct{}
	mixed        []ListedModel
	byProvider   map[string][]ListedModel
	fetchErr     error
	providerErrs []ProviderCatalogError
}

type ProviderCatalogError struct {
	Provider string
	Err      error
}

var slashCatalogCache struct {
	mu     sync.Mutex
	active *slashCatalogPrefetch
}

func slashCatalogCacheKey(cfg *config.Root) (string, error) {
	if cfg == nil {
		return "", nil
	}
	var parts []string
	if p, err := paths.ConfigPath(); err == nil {
		if fi, err := os.Stat(p); err == nil {
			parts = append(parts, fi.ModTime().UTC().Format("20060102150405.999999999"))
		}
	}
	providers := config.ProviderList(cfg)
	sort.Slice(providers, func(i, j int) bool {
		return providers[i].Name < providers[j].Name
	})
	for i := range providers {
		pr := &providers[i]
		parts = append(parts, pr.Name, pr.BaseURL, string(pr.EffectiveAuthKind()), pr.EffectiveAPIProtocol())
	}
	parts = append(parts, cfg.Current.Provider, cfg.Current.Model)
	return strings.Join(parts, "\x00"), nil
}

func InvalidateSlashModelCatalogCache() {
	slashCatalogCache.mu.Lock()
	slashCatalogCache.active = nil
	slashCatalogCache.mu.Unlock()
}

func PrefetchSlashModelCatalog(ctx context.Context, cfg *config.Root, out io.Writer) {
	if cfg == nil || config.NeedsOnboard(cfg) {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	key, err := slashCatalogCacheKey(cfg)
	if err != nil || key == "" {
		return
	}
	slashCatalogCache.mu.Lock()
	if slashCatalogCache.active != nil && slashCatalogCache.active.key == key {
		slashCatalogCache.mu.Unlock()
		return
	}
	p := &slashCatalogPrefetch{key: key, done: make(chan struct{})}
	slashCatalogCache.active = p
	slashCatalogCache.mu.Unlock()
	go runSlashCatalogPrefetch(ctx, cfg, out, p)
}

func runSlashCatalogPrefetch(ctx context.Context, cfg *config.Root, out io.Writer, p *slashCatalogPrefetch) {
	defer close(p.done)
	mixed, byProv, err, provErrs := buildSlashModelCatalogs(ctx, cfg, false)
	p.mixed = mixed
	p.byProvider = byProv
	p.fetchErr = err
	p.providerErrs = provErrs
}

func buildSlashModelCatalogs(ctx context.Context, cfg *config.Root, refresh bool) ([]ListedModel, map[string][]ListedModel, error, []ProviderCatalogError) {
	providers := config.ProviderList(cfg)
	if len(providers) == 0 {
		return nil, nil, nil, nil
	}
	found, err := catalog.Load(ctx, cfg, providers, refresh)
	if err != nil {
		return nil, nil, err, nil
	}
	var mixed []ListedModel
	byProv := make(map[string][]ListedModel, len(found))
	var firstErr error
	var providerErrs []ProviderCatalogError
	for i, provider := range found {
		if provider.Error != "" {
			err := errors.New(provider.Error)
			if firstErr == nil {
				firstErr = err
			}
			providerErrs = append(providerErrs, ProviderCatalogError{Provider: provider.Provider, Err: err})
			continue
		}
		all := orderListedModelsByProvider(orderListedModelsFromIDs(provider.Provider, provider.Models), provider.Provider)
		if len(all) == 0 {
			continue
		}
		byProv[provider.Provider] = all
		mixed = append(mixed, orderListedModelsFromIDs(provider.Provider, connect.FlagshipModels(&providers[i], provider.Models))...)
	}
	return mixed, byProv, firstErr, providerErrs
}

func waitSlashCatalogPrefetch(ctx context.Context, cfg *config.Root) *slashCatalogPrefetch {
	key, err := slashCatalogCacheKey(cfg)
	if err != nil || key == "" {
		return nil
	}
	slashCatalogCache.mu.Lock()
	p := slashCatalogCache.active
	slashCatalogCache.mu.Unlock()
	if p == nil || p.key != key {
		return nil
	}
	select {
	case <-p.done:
		return p
	case <-ctx.Done():
		return nil
	}
}

func fetchSlashModelCatalogCached(ctx context.Context, d Deps) ([]ListedModel, map[string][]ListedModel, error) {
	if StartupWasOffline() {
		clearStartupOffline()
		mixed, byProv, err, provErrs := buildSlashModelCatalogs(ctx, d.Cfg, true)
		updateActiveSlashCatalogPrefetch(mixed, byProv, err, provErrs)
		return resolveSlashModelCatalogResult(d.Out, mixed, byProv, err, provErrs)
	}
	if p := waitSlashCatalogPrefetch(ctx, d.Cfg); p != nil {
		return resolveSlashModelCatalogResult(d.Out, append([]ListedModel(nil), p.mixed...), cloneProviderCatalogMap(p.byProvider), p.fetchErr, p.providerErrs)
	}
	mixed, byProv, err, provErrs := buildSlashModelCatalogs(ctx, d.Cfg, false)
	return resolveSlashModelCatalogResult(d.Out, mixed, byProv, err, provErrs)
}

func resolveSlashModelCatalogResult(out io.Writer, mixed []ListedModel, byProv map[string][]ListedModel, err error, provErrs []ProviderCatalogError) ([]ListedModel, map[string][]ListedModel, error) {
	if len(mixed) == 0 {
		if len(provErrs) == 1 {
			return mixed, byProv, fmt.Errorf("provider %s: %w", provErrs[0].Provider, provErrs[0].Err)
		}
		return mixed, byProv, err
	}
	if out != nil && len(provErrs) > 0 {
		PrintProviderCatalogErrors(out, provErrs)
	}
	return mixed, byProv, nil
}

func updateActiveSlashCatalogPrefetch(mixed []ListedModel, byProv map[string][]ListedModel, err error, provErrs []ProviderCatalogError) {
	slashCatalogCache.mu.Lock()
	defer slashCatalogCache.mu.Unlock()
	if slashCatalogCache.active == nil {
		return
	}
	slashCatalogCache.active.mixed = mixed
	slashCatalogCache.active.byProvider = byProv
	slashCatalogCache.active.fetchErr = err
	slashCatalogCache.active.providerErrs = provErrs
}

func cloneProviderCatalogMap(in map[string][]ListedModel) map[string][]ListedModel {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string][]ListedModel, len(in))
	for k, v := range in {
		out[k] = append([]ListedModel(nil), v...)
	}
	return out
}

func InvalidateAndPrefetchSlashModelCatalog(ctx context.Context, cfg *config.Root, out io.Writer) {
	InvalidateSlashModelCatalogCache()
	PrefetchSlashModelCatalog(ctx, cfg, out)
}
