package server

import (
	"context"
	agentruntime "solomon/internal/agent/runtime"
	"solomon/internal/logging"
)

func (a *chatAPI) attachBrowser(ctx context.Context, runtime *agentruntime.Runtime, projectID, chatID string) {
	if a.browsers == nil {
		return
	}
	client, err := a.browsers.Get(projectID, chatID)
	if err != nil {
		logging.Log(logging.INFO_LOG_LEVEL, "chat browser unavailable", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return
	}
	runtime.Cloak = client
	runtime.CloakShared = true
	runtime.AttachWebBrowser(ctx)
}
