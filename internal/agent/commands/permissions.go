package commands

import (
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agentpermissions"
	"io"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

func RunAgentPermissions(out io.Writer, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("usage: /agent-permissions")
	}
	cfg, err := config.LoadOptional()
	if err != nil {
		return err
	}
	defaults := cfg.EffectiveAgentPermissions()
	active := agentpermissions.Active()
	_, err = fmt.Fprintf(out, "Active policy: Files %s (maximum %s), Web %s (maximum %s), Usage %s (not enforced)\nStored preferences: Files %s, Web %s, Usage %s\n", active.Files, active.MaxFiles, active.Web, active.MaxWeb, active.Usage, defaults.Files, defaults.Web, defaults.Usage)
	return err
}
