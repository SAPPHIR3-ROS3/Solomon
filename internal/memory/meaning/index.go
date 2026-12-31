package meaning

import (
	"context"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vectors"
)

const (
	tick       = 30 * time.Second
	tryAgain   = 10 * time.Minute
	batch      = 20
	percentGap = 5
)

var wake = make(chan struct{}, 1)

func Wake() {
	select {
	case wake <- struct{}{}:
	default:
	}
}

type Index struct {
	Config func(secrets bool) (*config.Root, error)

	shown memory.Meaning
}

func (i *Index) Run(ctx context.Context) {
	defer vectors.Default.Stop()
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	var failed time.Time
	for {
		if time.Since(failed) >= tryAgain {
			failed = time.Time{}
			if err := i.Step(ctx); ctx.Err() != nil {
				return
			} else if err != nil {
				failed = time.Now()
				logging.Log(logging.WARNING_LOG_LEVEL, "the search by meaning is not available", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-wake:
			failed = time.Time{}
		}
	}
}

func (i *Index) Step(ctx context.Context) error {
	cfg, err := i.Config(false)
	if err != nil {
		return err
	}
	saved, err := memory.ReadMeaning(ctx)
	if err != nil {
		return err
	}
	i.shown = saved
	if !cfg.MemoryByMeaning() {
		vectors.Default.Stop()
		return i.show(ctx, memory.Meaning{State: memory.MeaningOff})
	}
	if err := i.fill(ctx); err != nil && ctx.Err() == nil {
		if shown := i.show(ctx, memory.Meaning{State: memory.MeaningFailed, Problem: err.Error()}); shown != nil {
			return shown
		}
		return err
	}
	return ctx.Err()
}

func (i *Index) fill(ctx context.Context) error {
	if i.shown.State != memory.MeaningIndexing && i.shown.State != memory.MeaningReady {
		preparing, stop := context.WithCancel(ctx)
		defer stop()
		err := vectors.Default.Prepare(preparing, func(percent int) {
			if !i.wanted() {
				stop()
			}
			if percent%percentGap == 0 {
				_ = i.show(ctx, memory.Meaning{State: memory.MeaningDownloading, Percent: percent})
			}
		})
		if !i.wanted() {
			Wake()
			return nil
		}
		if err != nil {
			return err
		}
	}
	for {
		drawers, missing, err := memory.WithoutVector(ctx, batch)
		if err != nil {
			return err
		}
		if missing == 0 {
			return i.show(ctx, memory.Meaning{State: memory.MeaningReady})
		}
		if err := i.show(ctx, memory.Meaning{State: memory.MeaningIndexing, Missing: missing}); err != nil {
			return err
		}
		for _, drawer := range drawers {
			if err := memory.IndexDrawer(ctx, drawer); err != nil {
				return err
			}
		}
		if !i.wanted() {
			Wake()
			return nil
		}
	}
}

func (i *Index) wanted() bool {
	cfg, err := i.Config(false)
	return err == nil && cfg.MemoryByMeaning()
}

func (i *Index) show(ctx context.Context, status memory.Meaning) error {
	if status == i.shown {
		return nil
	}
	i.shown = status
	return memory.SaveMeaning(ctx, status)
}
