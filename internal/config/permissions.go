package config

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/pelletier/go-toml/v2"
)

type AgentPermissionDefaults struct {
	Files string `toml:"files" json:"files"`
	Web   string `toml:"web" json:"web"`
	Usage string `toml:"usage" json:"usage"`
}

func CompiledAgentPermissions() AgentPermissionDefaults {
	return AgentPermissionDefaults{Files: "workspace", Web: "none", Usage: "ask-execution"}
}

var fileAccessOrder = [...]string{"none", "workspace", "user", "system"}

type AgentPermissionPolicy struct {
	AgentPermissionDefaults
	MaxFiles string `json:"maxFiles"`
}

func CompiledAgentPermissionPolicy() AgentPermissionPolicy {
	return AgentPermissionPolicy{AgentPermissionDefaults: CompiledAgentPermissions(), MaxFiles: "workspace"}
}

func ValidFileAccess(value string) bool {
	return slices.Contains(fileAccessOrder[:], value)
}

func (policy AgentPermissionPolicy) ResolveFileAccess(requested string) (string, error) {
	if requested == "" {
		requested = policy.Files
	}
	level := slices.Index(fileAccessOrder[:], requested)
	if level < 0 {
		return "", fmt.Errorf("unknown file access level %q", requested)
	}
	if level > slices.Index(fileAccessOrder[:], policy.MaxFiles) {
		return "", fmt.Errorf("file access level %q exceeds the authorized maximum %q", requested, policy.MaxFiles)
	}
	return requested, nil
}

func (r *Root) EffectiveAgentPermissions() AgentPermissionDefaults {
	permissions := r.AgentPermissions
	if !ValidFileAccess(permissions.Files) {
		permissions.Files = "workspace"
	}
	if !slices.Contains([]string{"none", "ask", "ask-new-sites", "open"}, permissions.Web) {
		permissions.Web = "ask-new-sites"
	}
	if !slices.Contains([]string{"read-only", "ask", "ask-execution", "full"}, permissions.Usage) {
		permissions.Usage = "ask-execution"
	}
	return permissions
}

func readAgentPermissionDefaults() (AgentPermissionDefaults, error) {
	var file struct {
		AgentPermissions AgentPermissionDefaults `toml:"agent_permissions"`
	}
	path, err := paths.ConfigPath()
	if err != nil {
		return file.AgentPermissions, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return file.AgentPermissions, nil
	}
	if err != nil {
		return file.AgentPermissions, err
	}
	err = toml.Unmarshal(data, &file)
	return file.AgentPermissions, err
}
