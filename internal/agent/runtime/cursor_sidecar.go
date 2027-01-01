package agentruntime

import (
	"context"

	cursoragent "solomon/internal/integrations/cursor/agent"
)

func (r *Runtime) ensureCursorSidecar(ctx context.Context) error {
	return cursoragent.EnsureSidecar(ctx, r.Cfg, r.Prov, r.ProjRoot, r.Out)
}
