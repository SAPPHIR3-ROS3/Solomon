package test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func TestSandboxAllowedPathsIncludeChatFileAttachments(t *testing.T) {
	sess := &chatstore.Session{
		ImageFiles:      map[int]string{0: "/data/images/0.png"},
		FileAttachments: map[string]string{"[file-1-0: spec.pdf]": "/data/attachments/file-1/spec.pdf"},
	}
	got := agentruntime.SessionAllowedPathsForTest(sess)
	if !slices.Contains(got, "/data/attachments/file-1/spec.pdf") || !slices.Contains(got, "/data/images/0.png") {
		t.Fatalf("allowed paths %v", got)
	}
}

func TestFileBoundaryErrorsExplainFilesLevel(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "spec.pdf")
	if err := os.WriteFile(outside, []byte("pdf"), 0600); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"path": outside, "intent": "read outside file"})
	cases := map[string]string{"none": "only files attached to this chat", "workspace": "raise Files to user", "user": "raise Files to system"}
	for access, hint := range cases {
		_, err := agenttools.Exec(t.Context(), &agenttools.Env{ProjRoot: root, FileAccess: access, AllowDeferredTools: true}, "agent", tooling.Invocation{Name: "readFile", Args: raw})
		if err == nil || !strings.Contains(err.Error(), "Files is "+access) || !strings.Contains(err.Error(), hint) {
			t.Fatalf("%s: %v", access, err)
		}
	}
	if _, err := agenttools.Exec(t.Context(), &agenttools.Env{ProjRoot: root, FileAccess: "workspace", AllowedPaths: []string{outside}, AllowDeferredTools: true}, "agent", tooling.Invocation{Name: "readFile", Args: raw}); err != nil {
		t.Fatalf("attached file rejected: %v", err)
	}
}
