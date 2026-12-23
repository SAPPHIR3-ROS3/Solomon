package agentruntime

import (
	"context"
	"fmt"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/turnloop"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
)

func (r *Runtime) StartResearchJob(query, category string) (research.JobRecord, error) {
	return r.startResearchJob(context.Background(), query, category)
}

func (r *Runtime) startResearchJob(ctx context.Context, query, category string) (research.JobRecord, error) {
	parentChatID := ""
	if r.Session != nil {
		parentChatID = r.Session.ID
	}
	return r.runResearch(ctx, func(ctx context.Context, req research.StartRequest) (research.JobRecord, error) {
		req.Question, req.Category, req.ParentChatID = query, category, parentChatID
		return research.GlobalManager().Start(ctx, req)
	})
}

func (r *Runtime) ResumeResearch(target string) (research.JobRecord, error) {
	return r.runResearch(context.Background(), func(ctx context.Context, req research.StartRequest) (research.JobRecord, error) {
		return research.GlobalManager().Resume(ctx, r.ProjHex, target, req)
	})
}

// runResearch shares web resources and terminal progress reporting between new and resumed jobs.
func (r *Runtime) runResearch(ctx context.Context, run func(context.Context, research.StartRequest) (research.JobRecord, error)) (research.JobRecord, error) {
	if r.EphemeralSession && !r.HostPersisted {
		return research.JobRecord{}, fmt.Errorf("research persistence disabled for ephemeral parent session")
	}
	out := r.Out
	webSearch, webFetch, sources, release := r.researchWebResources()
	record, err := run(r.webContext(ctx), research.StartRequest{
		ProjectHex: r.ProjHex,
		Model:      r.Model,
		Cfg:        r.Cfg,
		Backend:    r.Backend,
		Search:     webSearch,
		Fetch:      webFetch,
		Sources:    sources,
		OnProgress: func(rec research.JobRecord, ev research.ProgressEvent) {
			if !r.machineMode() {
				turnloop.WriteSystemDeferred(out, research.FormatProgressLine(rec, ev))
			}
		},
		OnDone: func(rec research.JobRecord) {
			defer release()
			if r.machineMode() {
				return
			}
			switch rec.Status {
			case research.StatusDone:
				turnloop.WriteSystemDeferred(out, research.FormatDoneMessage(rec))
			case research.StatusFailed:
				turnloop.WriteSystemDeferred(out, fmt.Sprintf("research %s failed\n\t%s", rec.Title, rec.Error))
			case research.StatusCancelled:
				turnloop.WriteSystemDeferred(out, fmt.Sprintf("research %s cancelled", rec.Title))
			case research.StatusPaused:
				turnloop.WriteSystemDeferred(out, research.FormatPausedMessage(rec))
			}
		},
	})
	if err != nil {
		release()
	}
	return record, err
}

func (r *Runtime) ResearchStatus(target string) (research.JobRecord, error) {
	return r.ResearchStatusForProject(r.ProjHex, target)
}

func (r *Runtime) ResearchStatusForProject(projectHex, target string) (research.JobRecord, error) {
	return research.GlobalManager().Get(projectHex, target)
}

func (r *Runtime) CancelResearch(target string) error {
	return research.GlobalManager().Cancel(r.ProjHex, target)
}

func (r *Runtime) DeleteResearch(target string) error {
	return research.GlobalManager().Delete(r.ProjHex, target)
}

func (r *Runtime) ListResearch() ([]research.JobRecord, error) {
	return research.GlobalManager().List(r.ProjHex)
}
