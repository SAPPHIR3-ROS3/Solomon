// Package editor answers the editors that use Solomon through the Agent Client
// Protocol. solomon acp only carries the messages between the editor and here.
package editor

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/acp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/acp/bridge"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/gorilla/websocket"
)

// Host is what the daemon gives to the sessions of an editor.
type Host struct {
	Web     *webaccess.Broker
	Prepare func(*agentruntime.Runtime)
	Working func() (done func())
}

func (h Host) Serve(ctx context.Context, connection *websocket.Conn) error {
	link, err := bridge.Accept(connection)
	if err != nil {
		return err
	}
	home, err := paths.SolomonHome()
	if err != nil {
		return err
	}
	logging.Diagnostic("ACP starting", nil)
	server := acp.New(link, func(ctx context.Context, cwd string, servers []json.RawMessage) (acp.Runner, error) {
		return h.open(ctx, link.Hello, cwd, servers)
	})
	server.SetVersion(commands.LocalVersionString())
	if err := server.SetDatabaseStorage(ctx, home); err != nil {
		return err
	}
	defer server.CloseStorage()
	in, received := io.Pipe()
	go func() { received.CloseWithError(link.Receive(received)) }()
	return server.Serve(ctx, in)
}

func editorConfig(hello bridge.Hello) (*config.Root, *config.Provider, error) {
	saved, err := config.LoadOptional()
	if err != nil {
		return nil, nil, err
	}
	if err := config.UseSurface(saved, config.SurfaceACP); err != nil {
		return nil, nil, &acp.Error{Code: -32000, Message: err.Error()}
	}
	cfg, provider, err := config.ExecConfig(saved, func() (*config.ExecProvider, error) {
		if hello.Provider == nil {
			return nil, errors.New(hello.ProviderError)
		}
		return hello.Provider, nil
	})
	if err != nil {
		return nil, nil, &acp.Error{Code: -32000, Message: err.Error()}
	}
	return cfg, provider, nil
}
