package search

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/weblimit"
)

type BalancePlanner struct {
	Kind          string
	PrimaryOrder  []string
	FallbackOrder []string
	Store         BalanceStore
	Volatile      *MemoryBalanceStore
	Now           func() time.Time
	failures      sync.Map
}

func NewBalancePlanner(kind string, names []string, store BalanceStore, now func() time.Time) BalancePlanner {
	order := append([]string(nil), names...)
	sort.Strings(order)
	order = preferredAdapterOrder(order)
	primaryOrder := make([]string, 0, len(order))
	fallbackOrder := make([]string, 0, len(order))
	for _, name := range order {
		if name == ExaAdapterName || name == ParallelAdapterName {
			primaryOrder = append(primaryOrder, name)
		} else {
			fallbackOrder = append(fallbackOrder, name)
		}
	}
	if now == nil {
		now = time.Now
	}
	if store == nil {
		store = DefaultBalanceStore()
	}
	return BalancePlanner{
		Kind:          kind,
		PrimaryOrder:  primaryOrder,
		FallbackOrder: fallbackOrder,
		Store:         store,
		Volatile:      NewMemoryBalanceStore(BalanceState{}),
		Now:           now,
	}
}

func (p *BalancePlanner) ReservePrimary(primaries, fallbacks []string) (string, error) {
	var selected string
	month := p.currentMonth()
	_, err := p.Store.Update(func(state *BalanceState) error {
		normalizeBalanceState(state, month)
		selected = chooseBackend(*state, primaries)
		if selected == "" && len(fallbacks) > 0 {
			selected = fallbacks[0]
		}
		if selected == "" {
			return errors.New(p.Kind + " router has no configured adapters")
		}
		if p.IsPrimary(selected) {
			state.Counts[selected]++
		}
		return nil
	})
	if err == nil {
		return selected, nil
	}
	logging.Log(logging.WARNING_LOG_LEVEL, p.Kind+" balance persistence failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
	return p.reserveVolatile(month, "", primaries, fallbacks)
}

func (p *BalancePlanner) ReserveAttempt(backend string) error {
	if !p.IsPrimary(backend) {
		return nil
	}
	month := p.currentMonth()
	_, err := p.Store.Update(func(state *BalanceState) error {
		normalizeBalanceState(state, month)
		state.Counts[backend]++
		return nil
	})
	if err == nil {
		return nil
	}
	logging.Log(logging.WARNING_LOG_LEVEL, p.Kind+" balance persistence failed", logging.LogOptions{Params: map[string]any{"backend": backend, "err": err.Error()}})
	_, fallbackErr := p.reserveVolatile(month, backend, nil, nil)
	return fallbackErr
}

func (p *BalancePlanner) reserveVolatile(month, preferred string, primaries, fallbacks []string) (string, error) {
	var selected string
	_, err := p.Volatile.Update(func(state *BalanceState) error {
		normalizeBalanceState(state, month)
		if preferred != "" {
			selected = preferred
		} else {
			selected = chooseBackend(*state, primaries)
			if selected == "" && len(fallbacks) > 0 {
				selected = fallbacks[0]
			}
		}
		if selected == "" {
			return errors.New(p.Kind + " router has no configured adapters")
		}
		if p.IsPrimary(selected) {
			state.Counts[selected]++
		}
		return nil
	})
	return selected, err
}

func (p *BalancePlanner) RecordNext(backend, primary string, usedFallback bool) {
	next := ""
	if usedFallback && len(p.PrimaryOrder) > 0 {
		next = primary
	} else {
		for _, candidate := range p.PrimaryOrder {
			if candidate != backend {
				next = candidate
				break
			}
		}
	}
	month := p.currentMonth()
	_, err := p.Store.Update(func(state *BalanceState) error {
		normalizeBalanceState(state, month)
		state.Next = next
		return nil
	})
	if err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, p.Kind+" balance preference persistence failed", logging.LogOptions{Params: map[string]any{"backend": backend, "err": err.Error()}})
		_, _ = p.Volatile.Update(func(state *BalanceState) error {
			normalizeBalanceState(state, month)
			state.Next = next
			return nil
		})
	}
}

func (p *BalancePlanner) IsPrimary(backend string) bool {
	for _, name := range p.PrimaryOrder {
		if name == backend {
			return true
		}
	}
	return false
}

func (p *BalancePlanner) currentMonth() string {
	return p.Now().UTC().Format("2006-01")
}

func AttemptOrder(primary string, primaries, fallbacks []string) []string {
	out := []string{primary}
	for _, order := range [][]string{primaries, fallbacks} {
		for _, backend := range order {
			if backend != primary {
				out = append(out, backend)
			}
		}
	}
	return out
}

func normalizeBalanceState(state *BalanceState, month string) {
	if state.Counts == nil {
		state.Counts = map[string]int64{}
	}
	if state.Month != month {
		state.Month = month
		state.Counts = map[string]int64{}
		state.Next = ""
	}
	for name, count := range state.Counts {
		if count < 0 {
			state.Counts[name] = 0
		}
	}
}

func chooseBackend(state BalanceState, order []string) string {
	var selected string
	var minimum int64
	for _, backend := range order {
		count := state.Counts[backend]
		if selected == "" || count < minimum {
			selected = backend
			minimum = count
		}
	}
	if state.Next != "" {
		for _, backend := range order {
			if backend == state.Next && state.Counts[backend] == minimum {
				return backend
			}
		}
	}
	return selected
}

func preferredAdapterOrder(order []string) []string {
	preferred := []string{ExaAdapterName, ParallelAdapterName}
	out := make([]string, 0, len(order))
	used := make(map[string]bool, len(order))
	for _, name := range preferred {
		for _, candidate := range order {
			if candidate == name {
				out = append(out, candidate)
				used[candidate] = true
			}
		}
	}
	for _, name := range order {
		if !used[name] {
			out = append(out, name)
		}
	}
	return out
}

func (p *BalancePlanner) CheckBackend(ctx context.Context, backend string, available func(context.Context) error) error {
	if available != nil {
		if err := available(ctx); err != nil {
			return err
		}
	}
	if value, blocked := p.failures.Load(backend); blocked {
		failure := value.(error)
		if limit, ok := failure.(*weblimit.Suspended); !ok || p.Now().Before(limit.Until) {
			return failure
		}
	}
	return nil
}

func (p *BalancePlanner) RecordFailure(ctx context.Context, backend string, err error, externalRateLimit bool) {
	if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return
	}
	if until, limited := weblimit.Reset(err, p.Now()); limited {
		if !externalRateLimit {
			p.failures.Store(backend, &weblimit.Suspended{Until: until})
		}
		return
	}
	p.failures.Store(backend, fmt.Errorf("%s backend suspended after failure: %w", p.Kind, err))
}
