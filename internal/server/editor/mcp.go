package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/acp"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	solomonmcp "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
)

func connectMCP(ctx context.Context, rt *agentruntime.Runtime, cwd string, servers []json.RawMessage) error {
	if len(servers) == 0 {
		rt.InitMCP(ctx)
		return nil
	}
	mc, err := solomonmcp.LoadConfig()
	if err != nil {
		return err
	}
	specs, err := acp.ParseMCP(servers)
	if err != nil {
		return err
	}
	requested := map[string]bool{}
	for _, item := range specs {
		requested[item.Name] = true
	}
	local := mc.Servers[:0]
	for _, item := range mc.Servers {
		if !requested[item.Name] {
			local = append(local, item)
		}
	}
	mc.Servers = local
	for _, item := range specs {
		if item.Type == "http" || item.Type == "sse" {
			if item.URL == "" {
				return fmt.Errorf("MCP server URL is required")
			}
			headers := map[string]string{}
			for _, h := range item.Headers {
				headers[h.Name] = h.Value
			}
			kind := solomonmcp.TransportStreamableHTTP
			if item.Type == "sse" {
				kind = solomonmcp.TransportSSE
			}
			mc.Servers = append(mc.Servers, solomonmcp.ServerConfig{Name: item.Name, Type: kind, URL: item.URL, Headers: headers, CWD: cwd})
			continue
		}
		if item.Command == "" || (item.Type != "" && item.Type != "stdio") {
			return fmt.Errorf("invalid stdio MCP server")
		}

		env := map[string]string{}
		for _, e := range item.Env {
			env[e.Name] = e.Value
		}
		mc.Servers = append(mc.Servers, solomonmcp.ServerConfig{Name: item.Name, Type: "stdio", Command: item.Command, Args: item.Args, Env: env, CWD: cwd})
	}
	rt.SetMCPManager(solomonmcp.NewManager(ctx, mc, os.Stderr))
	if err := rt.MCP.WaitReady(ctx); err != nil {
		return err
	}
	connected := map[string]bool{}
	for _, info := range rt.MCP.Servers() {
		connected[info.Name] = true
	}
	for _, spec := range specs {
		if !connected[spec.Name] {
			return fmt.Errorf("MCP server %s did not connect", spec.Name)
		}
	}
	return nil
}
