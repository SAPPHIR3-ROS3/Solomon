package catalog

import (
	"context"
	"net/http"
	"net/url"

	"solomon/internal/daemon"
)

func FromDaemon(ctx context.Context, providers []string, refresh bool) ([]Provider, error) {
	query := url.Values{"provider": providers}
	if refresh {
		query.Set("refresh", "1")
	}
	var models struct {
		Providers []Provider `json:"providers"`
	}
	err := daemon.Call(ctx, http.MethodGet, "/__solomon/models?"+query.Encode(), nil, &models)
	return models.Providers, err
}
