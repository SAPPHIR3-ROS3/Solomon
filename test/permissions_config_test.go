package test

import (
	"bytes"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

func TestAgentPermissionDefaultsPersist(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	root := config.EmptyRoot()
	want := config.AgentPermissionDefaults{Files: "none", Web: "ask", Usage: "read-only", Backend: "internal"}
	root.AgentPermissions = want
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	saved, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.EffectiveAgentPermissions(); got != want {
		t.Fatalf("loaded defaults = %+v, want %+v", got, want)
	}
	stale := *saved
	saved.AgentPermissions.Web = "open"
	if err := config.Save(saved); err != nil {
		t.Fatal(err)
	}
	stale.UserName = "Updated after permissions"
	if err := config.Save(&stale); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := commands.RunAgentPermissions(&out, nil); err != nil {
		t.Fatal(err)
	}
	active := agentpermissions.Active()
	wantOutput := fmt.Sprintf("Files default: %s; maximum: %s\nWeb default: %s; maximum: %s\nUsage default: %s; maximum: %s; backend: %s\n/agent-permissions <files|web|usage> <default|maximum> [level]\n/agent-permissions usage backend [internal|docker|podman]\n/agent-permissions web approved <list|search|revoke> [link or section]\n", active.Files, active.MaxFiles, active.Web, active.MaxWeb, active.Usage, active.MaxUsage, active.Backend)
	if got, want := out.String(), wantOutput; got != want {
		t.Fatalf("command output = %q, want %q", got, want)
	}
}
