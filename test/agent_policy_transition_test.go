package test

import (
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
)

func TestAgentFilePermissionsRevision(t *testing.T) {
	current := agentpermissions.State{Files: "workspace", MaxFiles: "workspace"}
	if _, err := current.WithFileAccess("user", true); err == nil {
		t.Fatal("accepted a default higher than the maximum")
	}
	next, err := current.WithFileAccess("user", false)
	if err != nil {
		t.Fatal(err)
	}
	if next.Revision != 1 || next.Previous != current.Digest() || next.Files != "workspace" || next.MaxFiles != "user" {
		t.Fatalf("unexpected revision: %+v", next)
	}
	limited, err := next.WithFileAccess("none", false)
	if err != nil {
		t.Fatal(err)
	}
	if limited.Revision != 2 || limited.Previous != next.Digest() || limited.MaxFiles != "none" || limited.Files != "none" {
		t.Fatalf("unexpected reduced policy: %+v", limited)
	}
	same, err := limited.WithFileAccess("none", true)
	if err != nil || same != limited {
		t.Fatalf("no-op changed revision: %+v, %v", same, err)
	}
}
