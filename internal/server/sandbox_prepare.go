package server

import (
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/project"
)

// prepareProjectSandboxes applies the one-time sandbox grants for the tool
// directories and every registered project when the server starts (after each
// install or update), and for every project registered later, so the first
// sandboxed command does not wait for them.
func prepareProjectSandboxes() {
	project.OnRegister = prepareProjectSandbox
	go func() {
		start := time.Now()
		isolation.PrepareTools()
		logging.Diagnostic("sandbox tools prepared", map[string]any{"duration_ms": time.Since(start).Milliseconds()})
		mapPath, err := paths.ProjectsMapPath()
		if err != nil {
			return
		}
		roots, err := project.RegisteredRoots(mapPath)
		if err != nil {
			logging.Diagnostic("sandbox preparation skipped", map[string]any{"error": err.Error()})
			return
		}
		for _, root := range roots {
			prepareProjectSandbox(root)
		}
	}()
}

func prepareProjectSandbox(root string) {
	start := time.Now()
	err := isolation.PrepareWorkspace(root)
	fields := map[string]any{"root": root, "duration_ms": time.Since(start).Milliseconds()}
	if err != nil {
		fields["error"] = err.Error()
	}
	logging.Diagnostic("project sandbox prepared", fields)
}
