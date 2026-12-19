package agentruntime

import (
	"context"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
)

func (r *Runtime) researchWebResources() (search.Engine, webfetch.Fetcher, research.SourceLoader, func()) {
	if r.MCP == nil {
		return r.WebSearch, r.WebFetch, r.researchSources(nil), func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	worker := &Runtime{Cfg: r.Cfg, ProjRoot: r.ProjRoot, ProjHex: r.ProjHex, FileAccess: r.FileAccess, Usage: r.Usage, ApproveUsage: r.ApproveUsage, WebAccess: r.WebAccess, ApproveWeb: r.ApproveWeb}
	r.chatPersistMu.Lock()
	if r.Session != nil {
		worker.Session = &chatstore.Session{ID: r.Session.ID, CreatedAt: r.Session.CreatedAt}
	}
	r.chatPersistMu.Unlock()
	worker.InitMCP(ctx)
	var once sync.Once
	webSearch, webFetch := r.WebSearch, r.WebFetch
	if r.Cfg.EffectiveWebSearchEngine() == search.InternalEngineName {
		webSearch, webFetch = worker.WebSearch, worker.WebFetch
	}
	return webSearch, webFetch, r.researchSources(worker.MCP), func() {
		once.Do(func() {
			cancel()
			if worker.MCP != nil {
				_ = worker.MCP.Close()
			}
			if worker.Cloak != nil {
				_ = worker.Cloak.Close()
			}
		})
	}
}
