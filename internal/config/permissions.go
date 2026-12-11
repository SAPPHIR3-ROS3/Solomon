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
	MaximumFiles string `toml:"max_files,omitempty" json:"-"`
	MaximumWeb   string `toml:"max_web,omitempty" json:"-"`
	MaximumUsage string `toml:"max_usage,omitempty" json:"-"`
	Files        string `toml:"files" json:"files"`
	Web          string `toml:"web" json:"web"`
	Usage        string `toml:"usage" json:"usage"`
	Backend      string `toml:"backend" json:"backend"`
}

func CompiledAgentPermissions() AgentPermissionDefaults {
	return AgentPermissionDefaults{Files: "workspace", Web: "ask", Usage: "ask-execution", Backend: "internal"}
}

var fileAccessOrder = [...]string{"none", "workspace", "user", "system"}

type AgentPermissionPolicy struct {
	AgentPermissionDefaults
	MaxFiles string `json:"maxFiles"`
	MaxWeb   string `json:"maxWeb"`
	MaxUsage string `json:"maxUsage"`
}

func CompiledAgentPermissionPolicy() AgentPermissionPolicy {
	return AgentPermissionPolicy{AgentPermissionDefaults: CompiledAgentPermissions(), MaxFiles: "workspace", MaxWeb: "ask-new-links", MaxUsage: "ask-execution"}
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
	if permissions.Web == "ask-new-sites" {
		permissions.Web = "ask-new-links"
	}
	if !ValidWebAccess(permissions.Web) {
		permissions.Web = "ask"
	}
	if !slices.Contains([]string{"read-only", "ask", "ask-execution", "full"}, permissions.Usage) {
		permissions.Usage = "ask-execution"
	}
	if !ValidIsolationBackend(permissions.Backend) {
		permissions.Backend = "internal"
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

var webAccessOrder = [...]string{"none", "ask", "ask-new-links", "open"}

func ValidWebAccess(value string) bool { return slices.Contains(webAccessOrder[:], value) }

func (policy AgentPermissionPolicy) ResolveWebAccess(requested string) (string, error) {
	if requested == "" {
		requested = policy.Web
	}
	level := slices.Index(webAccessOrder[:], requested)
	if level < 0 {
		return "", fmt.Errorf("unknown web access level %q", requested)
	}
	if level > slices.Index(webAccessOrder[:], policy.MaxWeb) {
		return "", fmt.Errorf("web access level %q exceeds the authorized maximum %q", requested, policy.MaxWeb)
	}
	return requested, nil
}
