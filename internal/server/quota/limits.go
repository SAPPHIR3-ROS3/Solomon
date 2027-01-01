package quota

import (
	"context"
	"errors"
	"time"

	"solomon/internal/config"
	claudeint "solomon/internal/integrations/claude"
	"solomon/internal/memory/capture"
)

func Limits(ctx context.Context, cfg *config.Root, p *config.Provider) ([]capture.Limit, error) {
	var usage apiProviderQuota
	switch {
	case p.IsClaudeSub():
		usage = claudeUsage.load(ctx, claudeint.ReadPlanUsage, time.Now())
	case p.IsChatGPTSub(), p.IsCursorSub():
		usage = loadProviderQuota(ctx, cfg, p)
	default:
		return nil, nil
	}
	if usage.Error != "" {
		return nil, errors.New(usage.Error)
	}
	return captureLimits(usage.Bars), nil
}

func captureLimits(bars []apiQuotaBar) []capture.Limit {
	var limits []capture.Limit
	for _, bar := range bars {
		if bar.WindowSeconds > 0 && !bar.HidePercent {
			limits = append(limits, capture.Limit{Label: bar.Label, Percent: bar.Percent, Window: time.Duration(bar.WindowSeconds) * time.Second})
		}
	}
	return limits
}
