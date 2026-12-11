package agentruntime

import (
	"context"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/title"
)

func (r *Runtime) GenerateWorktreeName(ctx context.Context, message string) (string, error) {
	if err := r.waitProviderReady(ctx); err != nil {
		return "", err
	}
	return title.WorktreeName(ctx, r.Backend, r.Client, r.Cfg, r.Model, message)
}
