package test

import (
	"bytes"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

func TestAgentPermissionDefaultsPersist(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	root := config.EmptyRoot()
	want := config.AgentPermissionDefaults{Files: "none", Web: "ask", Usage: "read-only"}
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
	if got, want := out.String(), "Active policy: Files workspace (maximum workspace), Web none, Usage ask-execution (not enforced)\nStored preferences: Files none, Web open, Usage read-only\n"; got != want {
		t.Fatalf("command output = %q, want %q", got, want)
	}
}
