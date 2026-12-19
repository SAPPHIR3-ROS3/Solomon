package research

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

func (m *Manager) run(ctx context.Context, req StartRequest, jobID string, resume *EngineResumeState) {
	defer m.finishRun(jobID)
	rec, ok := m.snapshotRecord(jobID)
	if !ok {
		return
	}
	var usage JobStats
	if resume != nil {
		usage.copyUsage(rec.Stats)
	}
	engine := NewEngine(EngineConfig{
		Cfg:      req.Cfg,
		Model:    req.Model,
		Question: rec.Question,
		Category: rec.Category,
		Resume:   resume,
		LLM:      NewBackendLLM(req.Backend, req.Cfg, req.Model, usage.recordUsage),
		Search:   req.Search,
		Fetch:    req.Fetch,
		Sources:  req.Sources,
		IsCancelled: func() bool {
			select {
			case <-ctx.Done():
				return true
			default:
				return false
			}
		},
		OnProgress: func(ev ProgressEvent) {
			m.updateProgress(jobID, ev, req.OnProgress)
		},
		OnPersist: func(_ *JobRecord) {
			if snapshot, ok := m.snapshotRecord(jobID); ok {
				_ = m.persist(snapshot)
			}
		},
	})
	if resume != nil {
		engine.restoreURLAttempts(rec.Stats, rec.URLAttempts)
		m.mutateRecord(jobID, func(current *JobRecord) { copyURLStats(&current.Stats, engine.urlStats) })
	}

	markdown, findings, stats, meta, err := engine.Run(ctx)
	stats.copyUsage(usage)
	stats.Model = req.Model

	if ctx.Err() != nil {
		cp := engine.CheckpointState()
		snapshot, ok := m.mutateRecord(jobID, func(current *JobRecord) {
			applyCheckpoint(current, cp)
			applyEngineResults(current, findings, meta, stats)
			current.Status = StatusCancelled
			current.Error = ctx.Err().Error()
			current.FinishedAt = time.Now().UTC()
		})
		if !ok {
			return
		}
		logging.Log(logging.INFO_LOG_LEVEL, "research job cancelled", logging.LogOptions{Params: map[string]any{"job_id": snapshot.ID, "slug": snapshot.Slug}})
		_ = m.persist(snapshot)
		if req.OnDone != nil {
			req.OnDone(snapshot)
		}
		return
	}
	if err != nil {
		cp := engine.CheckpointState()
		if errors.Is(err, ErrPausedLLM) {
			detail := pauseDetail(err)
			snapshot, ok := m.mutateRecord(jobID, func(current *JobRecord) {
				applyCheckpoint(current, cp)
				applyEngineResults(current, findings, meta, stats)
				current.Status = StatusPaused
				current.Error = detail
			})
			if !ok {
				return
			}
			logging.Log(logging.WARNING_LOG_LEVEL, "research job paused", logging.LogOptions{Params: map[string]any{"job_id": snapshot.ID, "slug": snapshot.Slug, "err": snapshot.Error}})
			_ = m.persist(snapshot)
			if req.OnDone != nil {
				req.OnDone(snapshot)
			}
			return
		}
		detail := err.Error()
		snapshot, ok := m.mutateRecord(jobID, func(current *JobRecord) {
			applyCheckpoint(current, cp)
			applyEngineResults(current, findings, meta, stats)
			current.Status = StatusFailed
			current.Error = detail
			current.FinishedAt = time.Now().UTC()
		})
		if !ok {
			return
		}
		logging.Log(logging.ERROR_LOG_LEVEL, "research job failed", logging.LogOptions{Params: map[string]any{"job_id": snapshot.ID, "slug": snapshot.Slug, "err": snapshot.Error}})
		_ = m.persist(snapshot)
		if req.OnDone != nil {
			req.OnDone(snapshot)
		}
		return
	}

	htmlBody, htmlErr := engine.RenderHTML(rec.Title, markdown, stats)
	if htmlErr != nil {
		detail := htmlErr.Error()
		snapshot, ok := m.mutateRecord(jobID, func(current *JobRecord) {
			applyEngineResults(current, findings, meta, stats)
			current.Status = StatusFailed
			current.Error = detail
			current.FinishedAt = time.Now().UTC()
		})
		if !ok {
			return
		}
		logging.Log(logging.ERROR_LOG_LEVEL, "research HTML render failed", logging.LogOptions{Params: map[string]any{"job_id": snapshot.ID, "slug": snapshot.Slug, "err": snapshot.Error}})
		_ = m.persist(snapshot)
		if req.OnDone != nil {
			req.OnDone(snapshot)
		}
		return
	}
	htmlPath, err := chatstore.ResearchHTMLPath(rec.ProjectHex, rec.Slug)
	if err != nil {
		detail := err.Error()
		snapshot, ok := m.mutateRecord(jobID, func(current *JobRecord) {
			applyEngineResults(current, findings, meta, stats)
			current.Status = StatusFailed
			current.Error = detail
			current.FinishedAt = time.Now().UTC()
		})
		if !ok {
			return
		}
		_ = m.persist(snapshot)
		if req.OnDone != nil {
			req.OnDone(snapshot)
		}
		return
	}
	if err := os.WriteFile(htmlPath, []byte(htmlBody), 0o600); err != nil {
		detail := err.Error()
		snapshot, ok := m.mutateRecord(jobID, func(current *JobRecord) {
			applyEngineResults(current, findings, meta, stats)
			current.Status = StatusFailed
			current.Error = detail
			current.FinishedAt = time.Now().UTC()
		})
		if !ok {
			return
		}
		_ = m.persist(snapshot)
		if req.OnDone != nil {
			req.OnDone(snapshot)
		}
		return
	}

	cp := engine.CheckpointState()
	snapshot, ok := m.mutateRecord(jobID, func(current *JobRecord) {
		applyCheckpoint(current, cp)
		applyEngineResults(current, findings, meta, stats)
		current.HTMLPath = htmlPath
		current.Status = StatusDone
		current.Phase = PhaseWriting
		current.FinishedAt = time.Now().UTC()
	})
	if !ok {
		return
	}
	logging.Log(logging.INFO_LOG_LEVEL, "research job complete", logging.LogOptions{Params: map[string]any{"job_id": snapshot.ID, "slug": snapshot.Slug, "html_path": snapshot.HTMLPath}})
	_ = m.persist(snapshot)
	if req.OnDone != nil {
		req.OnDone(snapshot)
	}
}
