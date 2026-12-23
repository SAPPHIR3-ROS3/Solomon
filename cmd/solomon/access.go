package main

import (
	"fmt"
	"slices"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

type sessionAccess struct {
	Files string `json:"files,omitempty"`
	Web   string `json:"web,omitempty"`
	Usage string `json:"usage,omitempty"`
}

type accessLevel struct{ value, name, description string }

var (
	fileLevels = []accessLevel{
		{"none", "No access", "Block file access"},
		{"workspace", "Workspace", "Access files in the session directory"},
		{"user", "User files", "Access the user's files"},
		{"system", "System", "Access files across the system"},
	}
	webLevels = []accessLevel{
		{"none", "No access", "Block web access"},
		{"ask", "Ask first", "Ask before each web request"},
		{"ask-new-links", "Ask for new links", "Ask only for links that were not approved"},
		{"open", "Open web", "Allow web requests without asking"},
	}
	usageLevels = []accessLevel{
		{"read-only", "Read only", "Block changes and command execution"},
		{"ask", "Ask first", "Ask before each sandboxed action"},
		{"ask-execution", "Ask for execution", "Ask before running commands on the host"},
		{"full", "Full access", "Allow changes and commands without asking"},
	}
)

func (r *acpRunner) applyAccess() {
	policy := agentpermissions.Active()
	rt := r.runtime
	previous := sessionAccess{Files: rt.FileAccess, Web: rt.WebAccess, Usage: r.activeUsage}
	rt.FileAccess, rt.WebAccess = agentpermissions.ChatAccess(policy, r.access.Files, r.access.Web)
	rt.Usage, r.activeUsage = r.access.Usage, effectiveUsage(policy, r.access.Usage)
	if previous == (sessionAccess{Files: rt.FileAccess, Web: rt.WebAccess, Usage: r.activeUsage}) || r.clientMCP {
		return
	}
	if rt.MCP != nil {
		_ = rt.MCP.Close()
	}
	rt.InitMCP(r.lifetime)
}

func effectiveUsage(policy config.AgentPermissionPolicy, requested string) string {
	level, err := policy.ResolveUsage(requested)
	if err != nil {
		return policy.MaxUsage
	}
	return level
}

func (r *acpRunner) configureAccess(key, value string) error {
	if value == "" {
		return fmt.Errorf("%s access level is required", key)
	}
	policy := agentpermissions.Active()
	next, fallback, resolve := &r.access.Files, policy.Files, policy.ResolveFileAccess
	switch key {
	case "web":
		next, fallback, resolve = &r.access.Web, policy.Web, policy.ResolveWebAccess
	case "usage":
		next, fallback, resolve = &r.access.Usage, policy.Usage, policy.ResolveUsage
	}
	level, err := resolve(value)
	if err != nil {
		return err
	}
	if level == fallback {
		level = ""
	}
	*next = level
	r.applyAccess()
	return nil
}

func (r *acpRunner) accessOptions() []any {
	policy := agentpermissions.Active()
	files, web := agentpermissions.ChatAccess(policy, r.access.Files, r.access.Web)
	return []any{
		accessOption("files", "File access", files, policy.MaxFiles, fileLevels),
		accessOption("web", "Web access", web, policy.MaxWeb, webLevels),
		accessOption("usage", "Usage access", effectiveUsage(policy, r.access.Usage), policy.MaxUsage, usageLevels),
	}
}

func accessOption(id, name, current, maximum string, levels []accessLevel) map[string]any {
	last := slices.IndexFunc(levels, func(level accessLevel) bool { return level.value == maximum })
	options := []any{}
	for _, level := range levels[:last+1] {
		options = append(options, map[string]any{"value": level.value, "name": level.name, "description": level.description})
	}
	return map[string]any{"id": id, "name": name, "category": "_permissions", "type": "select", "currentValue": current, "options": options}
}
