package editor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/acp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/acp/bridge"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/catalog"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/project"
)

type runner struct {
	runtime     *agentruntime.Runtime
	models      []string
	host        Host
	lifetime    context.Context
	clientMCP   bool
	access      sessionAccess
	activeUsage string
	meter       sessionMeter
	plan        planView
	emit        func(acp.Update)
}

func (h Host) open(ctx context.Context, hello bridge.Hello, cwd string, servers []json.RawMessage) (acp.Runner, error) {
	cfg, prov, err := editorConfig(hello)
	if err != nil {
		return nil, err
	}
	root, hash, err := project.Resolve(cwd)
	if err != nil {
		return nil, err
	}
	sessionID := make([]byte, 16)
	if _, err := rand.Read(sessionID); err != nil {
		return nil, err
	}
	sess := &chatstore.Session{ID: hex.EncodeToString(sessionID), CreatedAt: time.Now(), LastMessageAt: time.Now(), CheckpointLast: -1, CheckpointCP0: true}
	rt := agentruntime.NewRuntime(nil, cfg, prov, hash, root, sess)
	ready := false
	defer func() {
		if !ready {
			_ = rt.Close()
		}
	}()
	rt.EphemeralSession = true
	rt.HostPersisted = true
	rt.Out = io.Discard
	h.Prepare(rt)
	if err := rt.WaitReady(ctx); err != nil {
		return nil, err
	}
	if rt.Backend == nil {
		return nil, fmt.Errorf("provider backend initialization failed; see the Solomon log")
	}
	if err := connectMCP(ctx, rt, cwd, servers); err != nil {
		return nil, err
	}
	ready = true
	opened := &runner{
		runtime: rt, host: h, models: listModels(ctx, cfg), lifetime: ctx, clientMCP: len(servers) != 0,
		activeUsage: effectiveUsage(agentpermissions.Active(), rt.Usage),
	}
	rt.OnUsage = opened.noteUsage
	go opened.meter.load(ctx)
	return opened, nil
}

func listModels(ctx context.Context, cfg *config.Root) []string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	found, err := catalog.Load(ctx, cfg, config.ProviderList(cfg), false)
	if err != nil {
		return nil
	}
	ids := []string{}
	for _, provider := range found {
		// Some catalogs are public: without credentials their models cannot be used.
		if saved := config.ProviderByName(cfg, provider.Provider); provider.Error != "" || saved != nil && config.MissingAPIKey(saved) {
			continue
		}
		for _, model := range provider.Models {
			ids = append(ids, provider.Provider+"/"+model)
		}
	}
	slices.Sort(ids)
	return ids
}

func (r *runner) Close() error { return r.runtime.Close() }
