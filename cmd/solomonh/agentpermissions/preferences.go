package agentpermissions

import "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"

func SavePreferences() error {
	root, err := config.LoadOptional()
	if err != nil {
		return err
	}
	policy := Active()
	root.AgentPermissions = policy.AgentPermissionDefaults
	root.AgentPermissions.MaximumFiles = policy.MaxFiles
	root.AgentPermissions.MaximumWeb = policy.MaxWeb
	root.AgentPermissions.MaximumUsage = policy.MaxUsage
	return config.Save(root)
}
