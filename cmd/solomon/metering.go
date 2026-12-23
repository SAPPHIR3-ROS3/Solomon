package main

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/acp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelsdev"
)

type sessionMeter struct {
	mu      sync.Mutex
	cost    *float64
	catalog atomic.Pointer[modelsdev.Catalog]
}

func (m *sessionMeter) load(ctx context.Context) {
	if catalog, err := modelsdev.Load(ctx); err == nil {
		m.catalog.Store(&catalog)
	}
}

func (m *sessionMeter) add(cost *float64) {
	if cost == nil || *cost < 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	total := *cost
	if m.cost != nil {
		total += *m.cost
	}
	m.cost = &total
}

func (m *sessionMeter) total() *float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cost
}

func (m *sessionMeter) restore(cost *float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cost = cost
}

func (r *acpRunner) noteUsage(usage llm.UsageStats, main bool) {
	r.meter.add(usage.CostUSD)
	if !main || r.emit == nil {
		return
	}
	used := usage.PromptTokens + usage.ResponseTokens
	if usage.PromptTokens <= 0 {
		session, err := r.runtime.SnapshotSession()
		if err != nil {
			return
		}
		used = chatstore.EstimatePromptContext(session.Messages)
	}
	update := acp.Update{"sessionUpdate": "usage_update", "used": used, "size": r.contextSize()}
	if cost := r.meter.total(); cost != nil {
		update["cost"] = map[string]any{"amount": *cost, "currency": "USD"}
	}
	r.emit(update)
}

func (r *acpRunner) contextSize() int64 {
	if catalog := r.meter.catalog.Load(); catalog != nil {
		if model, ok := catalog.Lookup(r.runtime.Prov.Name, r.runtime.Prov.BaseURL, r.runtime.Model); ok && model.Limit.Context > 0 {
			return int64(model.Limit.Context)
		}
	}
	return r.runtime.CompactionThresholdTokens
}
